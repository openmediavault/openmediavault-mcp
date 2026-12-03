# Build, test and format omv-mcpd. Also used by debian/rules.
# Cross build: GOARCH=arm64 make build

BINARY := build/omv-mcpd

export CGO_ENABLED := 0
export GOTOOLCHAIN := local

build:
	go build -trimpath -ldflags "-s -w" -o $(BINARY) ./cmd/omv-mcpd

test:
	go vet ./...
	go test ./...

fix:
	go fmt ./...
	go mod tidy

clean:
	rm -rf build

.PHONY: build test fix clean
