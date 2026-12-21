# Agent Context Share

Share AI agent context — answers, ideas, reasoning notes — as markdown links.

An agent skill posts a piece of markdown to the service and gets back a short
`/share/xxxxxxxx` link to hand to the user. Shares are rendered as styled
markdown with optimized code blocks, expire after 24 hours by default, and the
creation rate is capped per client IP and globally.

> Under construction — the skill, the web UI and the deployment notes land here
> as the project is built.

## Stack

- Go backend on the standard library (`net/http`); PostgreSQL 17 via
  [pgx](https://github.com/jackc/pgx)
- React + Vite + TypeScript + Tailwind CSS frontend embedded into a single
  static binary via `go:embed`
- Hardened by default: strict security headers, JSON request logs with hashed
  client IPs, no CORS

## Local development

Prerequisites: Go 1.25+ (see `go.mod`), Docker with Compose, make, and
[golangci-lint](https://golangci-lint.run) v2.

```bash
cp .env.example .env                     # then adjust values
docker compose -f compose.dev.yaml up -d # local PostgreSQL on 127.0.0.1:5433
make dev                                 # server on http://127.0.0.1:8080
```

- `curl -i http://127.0.0.1:8080/healthz` — liveness probe (no database access)
- `curl -i http://127.0.0.1:8080/readyz` — readiness probe (checks the database)
- `curl --data-binary @note.md -H 'Content-Type: text/markdown' http://127.0.0.1:8080/api/shares` — create a share (201 with the JSON link envelope)
- `curl -i http://127.0.0.1:8080/api/shares/<id>` — read a share (200; 410 once expired; 404 after cleanup)

### Tests and checks

```bash
make lint   # go vet + golangci-lint
make test   # go test -race ./...
```

Integration tests that touch PostgreSQL run when `ACS_TEST_DATABASE_URL` is
set, e.g. `ACS_TEST_DATABASE_URL=postgres://acs:acs@127.0.0.1:5433/acs?sslmode=disable`
(matching `compose.dev.yaml`).

## Configuration

All configuration comes from `ACS_*` environment variables; see `.env.example`
for the full annotated list. Invalid values abort startup with the offending
variable named.
