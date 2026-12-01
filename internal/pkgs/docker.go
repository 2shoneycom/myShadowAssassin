package pkgs

import (
	"context"
	"encoding/json"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// collectDocker asks the docker daemon for exact usage. If the daemon is not
// running, it reports the VM disk file instead (never starts Docker).
func collectDocker(e *Env) []Item {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil
	}
	raw := dockerOut("system", "df", "-v", "--format", "json")
	if raw == nil {
		var items []Item
		for _, p := range []string{
			e.H("Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw"),
			e.H(".orbstack", "data"),
		} {
			if exists(p) {
				items = append(items, Item{Manager: "docker", Kind: KindImage, Name: "Docker VM 디스크", Path: p,
					Note:   "데몬이 꺼져 있어 상세 내역 없음 — Docker 실행 후 다시 확인",
					Remove: &Action{Desc: "Docker Desktop > Troubleshoot > Clean / Purge data", Manual: true}})
			}
		}
		return items
	}
	return parseDockerDF(raw, dockerOut("system", "df", "--format", "json"))
}

func dockerOut(args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return nil
	}
	return out
}

type dockerDFv struct {
	Images []struct {
		ID, Repository, Tag, UniqueSize, SharedSize, CreatedSince, Containers string
	}
	Containers []struct {
		ID, Names, Image, Size, State, Status, Mounts string
	}
	Volumes []struct {
		Name, Size, Links, Labels string
	}
	BuildCache []struct {
		Size, InUse string
	}
}

// parseDockerDF builds items from `docker system df -v` (per object) and
// `docker system df` (totals, used to size the layers shared between images).
func parseDockerDF(verbose, totals []byte) []Item {
	var d dockerDFv
	if json.Unmarshal(verbose, &d) != nil {
		return nil
	}
	var items []Item
	var uniqueSum int64
	type ctr struct{ name, state, status, mounts string }
	for _, im := range d.Images {
		name := im.Repository
		if im.Tag != "" && im.Tag != "<none>" {
			name += ":" + im.Tag
		}
		id := strings.TrimPrefix(im.ID, "sha256:")
		if len(id) > 12 {
			id = id[:12]
		}
		size := parseDockerSize(im.UniqueSize)
		uniqueSum += size
		note := im.CreatedSince
		if im.Containers != "" && im.Containers != "0" {
			note += " · 컨테이너 " + im.Containers + "개가 사용 중"
		}
		it := Item{Manager: "docker", Kind: KindImage, Name: name, Version: id, Size: size,
			Note: note, known: true,
			Remove: &Action{Desc: "docker image rm " + id, Argv: []string{"docker", "image", "rm", id}}}

		// Docker refuses to remove an image that any container (even a stopped
		// one) was created from. Find them up front instead of failing later.
		var users []ctr
		for _, c := range d.Containers {
			if containerUsesImage(c.Image, im.Repository, im.Tag, im.ID) {
				users = append(users, ctr{c.Names, c.State, c.Status, c.Mounts})
			}
		}
		var running, stopped []string
		var volumes []string
		for _, u := range users {
			if u.state == "running" || u.state == "restarting" || u.state == "paused" {
				running = append(running, u.name)
				continue
			}
			stopped = append(stopped, u.name)
			it.Remove.Pre = append(it.Remove.Pre, Step{Desc: "docker rm " + u.name, Argv: []string{"docker", "rm", u.name}})
			if u.mounts != "" {
				volumes = append(volumes, strings.Split(u.mounts, ",")...)
			}
		}
		switch {
		case len(running) > 0:
			it.Remove = &Action{Manual: true,
				Desc: "실행 중인 컨테이너가 사용 중: " + strings.Join(running, ", ") + " — 먼저 중지·삭제하세요"}
		case len(stopped) > 0:
			it.Remove.PreReason = "중지된 컨테이너가 사용 중: " + strings.Join(stopped, ", ")
			it.Remove.Desc = "docker rm " + strings.Join(stopped, " ") + " → docker image rm " + id
			if len(volumes) > 0 {
				it.Remove.Desc += " (볼륨은 유지: " + strings.Join(volumes, ", ") + ")"
			}
		}
		items = append(items, it)
	}
	// Shared layers = images total − Σ unique.
	var tot []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(totals)), "\n") {
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) == nil {
			tot = append(tot, m)
		}
	}
	for _, m := range tot {
		if m["Type"] == "Images" {
			if shared := parseDockerSize(m["Size"]) - uniqueSum; shared > 0 {
				items = append(items, Item{Manager: "docker", Kind: KindImage, Name: "(이미지 간 공유 레이어)",
					Size: shared, known: true, Note: "이를 쓰는 이미지를 모두 지워야 확보됨"})
			}
		}
	}
	for _, c := range d.Containers {
		it := Item{Manager: "docker", Kind: KindContainer, Name: c.Names, Version: c.Image,
			Size: parseDockerSize(c.Size), Note: c.Status, known: true}
		if c.State == "running" {
			it.Remove = &Action{Desc: "실행 중 — 먼저 중지하세요", Manual: true}
		} else {
			it.Remove = &Action{Desc: "docker rm " + c.Names, Argv: []string{"docker", "rm", c.Names}}
		}
		items = append(items, it)
	}
	for _, v := range d.Volumes {
		it := Item{Manager: "docker", Kind: KindVolume, Name: v.Name, Size: parseDockerSize(v.Size), known: true}
		if p := labelValue(v.Labels, "com.docker.compose.project"); p != "" {
			it.Note = "compose: " + p
		}
		if v.Links != "" && v.Links != "0" {
			it.Note = strings.TrimPrefix(it.Note+" · 컨테이너가 사용 중", " · ")
			it.Remove = &Action{Desc: "사용 중인 볼륨 — 컨테이너를 먼저 지우세요", Manual: true}
		} else {
			it.Remove = &Action{Desc: "docker volume rm " + v.Name + " (볼륨 데이터가 지워짐)",
				Argv: []string{"docker", "volume", "rm", v.Name}}
		}
		items = append(items, it)
	}
	var cache int64
	for _, b := range d.BuildCache {
		cache += parseDockerSize(b.Size)
	}
	if cache > 0 {
		items = append(items, Item{Manager: "docker", Kind: KindCache, Name: "빌드 캐시", Size: cache, known: true,
			Remove: &Action{Desc: "docker builder prune -f", Argv: []string{"docker", "builder", "prune", "-f"}}})
	}
	return items
}

// parseDockerSize parses docker's SI sizes: "0B", "20.5kB", "268.4MB", "1.439GB".
func parseDockerSize(s string) int64 {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mul    float64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"KB", 1e3}, {"B", 1}}
	for _, u := range units {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return 0
			}
			return int64(math.Round(f * u.mul))
		}
	}
	return 0
}

func labelValue(labels, key string) string {
	for _, kv := range strings.Split(labels, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// containerUsesImage matches a container's Image field against an image. The
// field holds whatever the container was created with: "repo:tag", "repo"
// (implicit :latest), or an image ID (when the tag has since moved).
func containerUsesImage(field, repo, tag, imageID string) bool {
	if field == "" {
		return false
	}
	if repo != "" && repo != "<none>" {
		if field == repo+":"+tag || (tag == "latest" && field == repo) {
			return true
		}
	}
	id := strings.TrimPrefix(imageID, "sha256:")
	f := strings.TrimPrefix(field, "sha256:")
	return len(f) >= 12 && strings.HasPrefix(id, f)
}
