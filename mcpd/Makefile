# Build, test and format omv-mcpd. Also used by debian/rules.
# Cross build: GOARCH=arm64 make build

BINARY := build/omv-mcpd
VERSION ?= dev

export CGO_ENABLED := 0
export GOTOOLCHAIN := local

build:
	go build -trimpath -ldflags "-s -w -X github.com/openmediavault/openmediavault-mcp/mcpd/internal/tools.Version=$(VERSION)" -o $(BINARY) ./cmd/omv-mcpd

test:
	go vet ./...
	go test ./...

fix:
	go fmt ./...
	go mod tidy

clean:
	rm -rf build

.PHONY: build test fix clean
