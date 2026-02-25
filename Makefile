BINARY := bin/gofile
PKG := ./cmd/gofile
VERSION_PKG := github.com/fdkevin0/gofile/cmd/gofile/cmd

# Use git metadata when available; otherwise fall back to "dev".
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X $(VERSION_PKG).version=$(VERSION)

.PHONY: build test clean

build:
	@mkdir -p $(dir $(BINARY))
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

test:
	go test ./...

clean:
	rm -rf bin
