# Simple Makefile for go

build:
	CGO_ENABLED=0 go build -o watui .

clean:
	go clean

run:
	go run .

install:
	CGO_ENABLED=0 go build -o "$$(go env GOPATH)/bin/watui" .

get:
	go get

update:
	go get -u

# One static binary per platform, no cgo: dist/watui-{darwin,linux}-{arm64,amd64}
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

dist:
	@mkdir -p dist
	@for os in darwin linux; do for arch in arm64 amd64; do \
		echo "building dist/watui-$$os-$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.VERSION=$(VERSION)" -o dist/watui-$$os-$$arch . || exit 1; \
	done; done
	@ls -l dist

.PHONY: dist
