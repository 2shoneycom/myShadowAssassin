.PHONY: build test run install snapshot release-check clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE    ?= $(shell date -u +%Y-%m-%d)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

build:
	go build -ldflags "$(LDFLAGS)" -o bin/shadow ./cmd/shadow

test:
	go test ./...

run: build
	./bin/shadow $(ARGS)

# Install into $(go env GOPATH)/bin
install:
	go install -ldflags "$(LDFLAGS)" ./cmd/shadow

# Validate the release config and build release artifacts locally (nothing is published).
release-check:
	goreleaser check
	goreleaser release --snapshot --clean --skip=publish

clean:
	rm -rf bin dist
