.PHONY: build test run clean

build:
	go build -o bin/shadow ./cmd/shadow

test:
	go test ./...

run: build
	./bin/shadow $(ARGS)

clean:
	rm -rf bin
