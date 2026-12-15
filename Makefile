BINARY  := flowgate
PKG     := ./cmd/flowgate
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build test race lint fmt vet bench demo clean

all: fmt vet lint test build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(PKG)

test:
	go test ./...

race:
	go test -race ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -l -w .

vet:
	go vet ./...

bench:
	go test -run '^$$' -bench . ./internal/bench/

demo: build
	./bin/$(BINARY) serve -token demo

clean:
	rm -rf bin dist
