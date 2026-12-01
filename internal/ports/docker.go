package ports

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Container is a running docker container that publishes a host port.
type Container struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Image         string `json:"image"`
	Status        string `json:"status"`
	ContainerPort string `json:"container_port"` // e.g. "5432/tcp"
	Compose       string `json:"compose_project,omitempty"`
	WorkingDir    string `json:"working_dir,omitempty"`
}

type dockerPS struct {
	ID     string `json:"ID"`
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	Status string `json:"Status"`
	Ports  string `json:"Ports"`
	Labels string `json:"Labels"`
}

// DockerExe returns the docker CLI path ("" when Docker is not installed),
// also finding Docker Desktop where PATH does not (see dockerexe_windows.go).
func DockerExe() string { return dockerExe() }

// DockerPorts maps published host TCP ports to their containers.
// Returns an empty map if docker is not installed or the daemon is not running.
func DockerPorts() map[int]*Container {
	docker := dockerExe()
	if docker == "" {
		return map[int]*Container{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, docker, "ps", "--format", "{{json .}}").Output()
	if err != nil {
		return map[int]*Container{}
	}
	return parseDockerPS(raw)
}

// "127.0.0.1:5434->5432/tcp", "0.0.0.0:8080-8081->80-81/tcp", ":::8080->80/tcp"
var portMapRe = regexp.MustCompile(`:(\d+)(?:-(\d+))?->(\d+)(?:-\d+)?/tcp`)

func parseDockerPS(raw []byte) map[int]*Container {
	res := map[int]*Container{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var d dockerPS
		if json.Unmarshal([]byte(line), &d) != nil {
			continue
		}
		labels := parseLabels(d.Labels)
		for _, m := range portMapRe.FindAllStringSubmatch(d.Ports, -1) {
			lo, _ := strconv.Atoi(m[1])
			hi := lo
			if m[2] != "" {
				hi, _ = strconv.Atoi(m[2])
			}
			cport, _ := strconv.Atoi(m[3])
			for hp := lo; hp <= hi; hp++ {
				res[hp] = &Container{
					ID:            d.ID,
					Name:          d.Names,
					Image:         d.Image,
					Status:        d.Status,
					ContainerPort: strconv.Itoa(cport+hp-lo) + "/tcp",
					Compose:       labels["com.docker.compose.project"],
					WorkingDir:    labels["com.docker.compose.project.working_dir"],
				}
			}
		}
	}
	return res
}

func parseLabels(s string) map[string]string {
	res := map[string]string{}
	for _, kv := range strings.Split(s, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			res[k] = v
		}
	}
	return res
}
