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

# The frontend targets below land with the web base work.
web-install:
	@echo "web-install: not implemented yet"

web-dev:
	@echo "web-dev: not implemented yet"

web-build:
	@echo "web-build: not implemented yet"

# The single-binary build lands with the web base work.
build-linux:
	@echo "build-linux: not implemented yet"

# Validate the distributable skill: required files present, shell syntax
# fine and shellcheck clean (shellcheck runs in CI; skipped locally when
# not installed).
skill:
	@test -f skills/agent-context-share/SKILL.md
	@test -f skills/agent-context-share/scripts/acs-share.sh
	@sh -n skills/agent-context-share/scripts/acs-share.sh
	@sh -n internal/skill/install.sh.tmpl
	@if command -v shellcheck >/dev/null 2>&1; then \
		shellcheck skills/agent-context-share/scripts/acs-share.sh internal/skill/install.sh.tmpl; \
	else \
		echo "shellcheck not installed; syntax checked with sh -n only (CI runs shellcheck)"; \
	fi
