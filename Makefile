VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')

.PHONY: all web server test clean

all: web server

web:
	cd web && npm ci --no-audit --no-fund && npm run build

server:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X linklet/internal/server.Version=$(or $(VERSION),dev)" -o linklet ./cmd/linklet

test:
	go vet ./...
	go test ./...

clean:
	rm -f linklet
	find internal/web/dist -mindepth 1 ! -name .keep -delete
