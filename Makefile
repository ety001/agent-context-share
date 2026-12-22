.PHONY: dev test lint web-install web-dev web-build build-linux skill

# Run the Go server locally with variables loaded from .env (create it from
# .env.example). Start the dev database first:
#   docker compose -f compose.dev.yaml up -d
dev:
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/acs

# Run all tests with the race detector. Integration tests additionally need
# ACS_TEST_DATABASE_URL (see .env.example).
test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

# Install frontend dependencies from the committed lockfile.
web-install:
	pnpm --dir web install --frozen-lockfile

# Run the Vite dev server; /api, /skill and the health endpoints are
# proxied to the local Go server on 127.0.0.1:8080.
web-dev:
	pnpm --dir web dev

# Build the frontend into web/dist, which is embedded into the binary. Vite
# empties the output directory on every run; the tracked .gitkeep is restored
# so the Go embed keeps compiling from a clean checkout.
web-build:
	pnpm --dir web build
	@touch web/dist/.gitkeep

# Build the self-contained Linux binary (frontend embedded) as
# dist/acs-linux-amd64.
build-linux: web-build
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o dist/acs-linux-amd64 ./cmd/acs

# Validate the distributable skill: required files present, shell syntax
# fine, the mandatory sanitize section documented, the secret scan clean on
# the skill's own docs and shellcheck clean (shellcheck runs in CI; skipped
# locally when not installed).
skill:
	@test -f skills/agent-context-share/SKILL.md
	@test -f skills/agent-context-share/scripts/acs-share.sh
	@sh -n skills/agent-context-share/scripts/acs-share.sh
	@sh -n internal/skill/install.sh.tmpl
	@grep -q '^## Sanitize before you share (mandatory)' skills/agent-context-share/SKILL.md
	@sh skills/agent-context-share/scripts/acs-share.sh --check skills/agent-context-share/SKILL.md
	@sh skills/agent-context-share/scripts/acs-share.sh --check README.md
	@if command -v shellcheck >/dev/null 2>&1; then \
		shellcheck skills/agent-context-share/scripts/acs-share.sh internal/skill/install.sh.tmpl; \
	else \
		echo "shellcheck not installed; syntax checked with sh -n only (CI runs shellcheck)"; \
	fi
