SRC = ./
BINARY = qq
DESTDIR = ~/.local/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -X github.com/JFryy/qq/cli.Version=$(VERSION)

all: build

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(SRC)

test: build
	./tests/test.sh
	go test ./... -v -cover

lint:
	golangci-lint run ./...

clean:
	rm -f bin/$(BINARY) qq_test_binary coverage.out coverage.html
	go clean -testcache

install: build test
	mkdir -p $(DESTDIR)
	cp bin/$(BINARY) $(DESTDIR)

demo: build
	@set -eu; repo=$$PWD; work=$$(mktemp -d); \
	trap 'rm -rf "$$work"' EXIT; \
	cp internal/tui/testdata/deployments.yaml docs/demo/deployment.yaml "$$work/"; \
	cp tests/test.tf "$$work/main.tf"; \
	cp tests/test.csv "$$work/sensors.csv"; \
	cp tests/test.msgpack "$$work/user.msgpack"; \
	cd "$$work"; \
	PATH="$$repo/bin:$$PATH" TMPDIR="$$PWD" vhs "$$repo/docs/qq.tape"; \
	ffmpeg -v error -framerate 12 -i frames/frame-text-%05d.png \
		-framerate 12 -i frames/frame-cursor-%05d.png \
		-loop 1 -framerate 12 -i window.png \
		-filter_complex '[0][1]overlay=format=auto[term];[2][term]overlay=(W-w)/2:H-h-(W-w)/2:format=auto:shortest=1' \
		-c:v libwebp_anim -lossless 1 -loop 0 demo.webp; \
	mv demo.webp "$$repo/docs/"

docker-push:
	docker buildx build --platform linux/amd64,linux/arm64 . -t jfryy/qq:latest --push

.PHONY: all build test lint clean install demo docker-push
