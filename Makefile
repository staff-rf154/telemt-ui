GO ?= go
NPM ?= npm
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: all build frontend test test-go test-frontend vet lint race docker compose-config install dev clean

all: build

build: frontend
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w -X github.com/staff-rf154/telemt-ui/internal/version.Version=$(VERSION)" -o bin/telemt-ui ./cmd/telemt-ui

frontend:
	cd frontend && $(NPM) ci --no-audit --no-fund && $(NPM) run build

test: test-go test-frontend

test-go:
	$(GO) test -race ./...

test-frontend:
	cd frontend && $(NPM) test -- --run

vet:
	$(GO) vet ./...

race:
	$(GO) test -race -count=1 ./...

docker:
	docker build -t telemt-ui/telemt-ui:$(VERSION) .

compose-config:
	docker compose -f deploy/docker-compose.yml config -q

dev:
	$(GO) run ./cmd/telemt-ui serve

clean:
	rm -rf bin internal/web/dist/assets internal/web/dist/index.html
	cd frontend && rm -rf node_modules dist
