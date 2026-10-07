# Simple Makefile for go

build:
	go build

clean:
	go clean

run:
	go run .

install:
	go install .

get:
	go get

update:
	go get -u

release:
	./release.sh

# One static binary per platform, no cgo: dist/whatscli-{darwin,linux}-{arm64,amd64}
VERSION := $(shell sed -n 's/^var VERSION string = "\(v[^"]*\)"$$/\1/p' main.go | head -n1)

dist:
	@mkdir -p dist
	@for os in darwin linux; do for arch in arm64 amd64; do \
		echo "building dist/whatscli-$$os-$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.VERSION=$(VERSION)" -o dist/whatscli-$$os-$$arch . || exit 1; \
	done; done
	@ls -l dist

.PHONY: dist
