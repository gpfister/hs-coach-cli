# Copyright (c) Greg PFISTER. FSL-1.1-MIT.

BINARY_NAME := hscli
BIN_DIR := bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
	-X github.com/gpfister/hs-coach-cli/internal/infrastructure/buildinfo.Version=$(VERSION) \
	-X github.com/gpfister/hs-coach-cli/internal/infrastructure/buildinfo.Commit=$(COMMIT)

.PHONY: build test lint clean

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY_NAME) ./cmd/hscli

test:
	go test -v -race ./...

lint:
	golangci-lint run

clean:
	rm -rf $(BIN_DIR) coverage.out coverage.html
