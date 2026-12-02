VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build web gen test lint vuln clean dev dev-oidc seed demo image release-snapshot

all: web build

## build: compile the binary (embeds web/build/app if present)
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/pigeonbox ./cmd/pigeonbox

## web: install deps and build the UI into web/build/app
web:
	cd web && bun install --frozen-lockfile && bun run build

## gen: regenerate OpenAPI spec and TypeScript client
gen:
	cd web && bun run gen:api

## test: run Go tests with the race detector
test:
	go test -race ./...

## lint: Go and web linters
lint:
	golangci-lint run ./...
	cd web && bun run lint && bun run check

## vuln: scan Go dependencies for known vulnerabilities
vuln:
	govulncheck ./...

## dev: run the server with text logs (use `cd web && bun run dev` for the UI)
dev:
	go run ./cmd/pigeonbox serve --auth none --log-format text --log-level debug

## dev-oidc: run the server with SSO login against Dex from compose.yaml (users in dev/dex.yaml).
##           Open $(BASE_URL); with `bun run dev` use BASE_URL=http://localhost:5173.
BASE_URL ?= http://localhost:8025
dev-oidc:
	docker compose up -d --wait dex
	PIGEONBOX_OIDC_CLIENT_SECRET=pigeonbox-dev-secret \
	go run ./cmd/pigeonbox serve --log-format text --log-level debug \
		--base-url $(BASE_URL) \
		--oidc-issuer http://127.0.0.1:5556/dex --oidc-client-id pigeonbox \
		--admin-emails admin@example.com

## seed: create an inbox and send test emails to a running server (`make dev`)
seed:
	./scripts/seed.sh $(INBOX)

## demo: re-record the README GIFs into docs/demo (after `make web build`; needs ffmpeg). SCENES="live message" for some only
demo:
	cd scripts/demo && bun install --frozen-lockfile && bunx playwright install chromium-headless-shell && bun run record.ts $(SCENES)

## image: build the Docker image for this machine (pigeonbox:dev)
image:
	docker build --build-arg VERSION=$(VERSION) -t pigeonbox:dev .

## release-snapshot: run the release pipeline locally without publishing (needs goreleaser v2)
release-snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -rf bin dist web/build/app
