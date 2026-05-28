BINARY := mercurys-fishbowl-db-agent
PKG     := ./cmd/agent
LDFLAGS := -s -w
GOFLAGS := -trimpath

.PHONY: build build-all build-windows build-mac build-linux test tidy clean run

build: build-mac

build-windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY).exe $(PKG)

build-mac:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-macos $(PKG)

build-linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux $(PKG)

build-all: build-windows build-mac build-linux

test:
	go test ./...

tidy:
	go mod tidy

clean:
	rm -rf dist

run:
	go run $(PKG) -config config.toml
