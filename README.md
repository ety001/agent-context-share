# Agent Context Share

Share AI agent context — answers, ideas, reasoning notes — as markdown links.

An agent skill posts a piece of markdown to the service and gets back a short
`/share/xxxxxxxx` link to hand to the user. Shares are rendered as styled
markdown with optimized code blocks, expire after 24 hours by default, and the
creation rate is capped per client IP and globally.

> Under construction — the web UI and the deployment notes land here as the
> project is built. The skill below is already installable.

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

## Install the skill

The distributable skill is served by the instance itself. Point the installer
at a directory where your agent looks for skills; the open cross-agent
convention is `~/.agents/skills` (see [agentskills.io](https://agentskills.io)):

```bash
curl -fsSL https://acs.akawa.ink/skill/install.sh | sh -s -- ~/.agents/skills
```

This installs `agent-context-share/SKILL.md` and
`agent-context-share/scripts/acs-share.sh` (the script needs only `curl`) and
prints the install path with a trial command. Share content from anywhere:

```bash
# share a markdown file
~/.agents/skills/agent-context-share/scripts/acs-share.sh path/to/note.md

# share stdin, against a local dev server
echo '# hi' | ~/.agents/skills/agent-context-share/scripts/acs-share.sh -u http://127.0.0.1:8080 -
```

The script prints the share URL as the only line on stdout. Exit codes:
0 success, 1 usage or network error, 2 other HTTP error, 3 rate limited
(HTTP 429, with the server's `retry_after` seconds on stderr), 4 possible
secret detected (nothing was posted).

The whole skill directory is also available as
`/skill/agent-context-share.tar.gz`, individual files under
`/skill/agent-context-share/`.

## Sanitize before sharing

Shares are public: anyone who obtains the link can read the page. Before
posting, replace secrets and identifying details — domains and hostnames, IP
addresses, usernames and emails, passwords and tokens, ports, server and
container names, internal service names, local paths, organization
identifiers, customer data — with consistent placeholders, and keep the
surrounding context readable. Generic software names, public data and brands
the user explicitly wants to keep are fine; when unsure, leave it out or ask.

The script backs this up: `--check` scans the content for high-confidence
secret patterns without posting, a plain run refuses to publish when
something matches (exit 4, nothing is sent), and `--allow-secrets` overrides
the refusal only after a human has reviewed the matches. SKILL.md documents
the full mandatory sanitize checklist.

## Security

The service ships no inline scripts and sends a strict
Content-Security-Policy: `script-src` never contains `'unsafe-inline'` or
`'strict-dynamic'`. Because deployments commonly sit behind a CDN, the CSP
additionally admits the Cloudflare Web Analytics beacon
(`https://static.cloudflareinsights.com` for the script,
`https://cloudflareinsights.com` for its report endpoint): the beacon is
injected by the CDN edge itself, independent of the `ACS_GA_ID` setting, so
the allowance is unconditional. The beacon reports back to the same origin,
which `connect-src 'self'` already covers.

Every response also carries a `Cache-Control` policy with `no-transform`.
CDN edges must never rewrite response bodies in transit: when rewriting is
allowed, Cloudflare injects features such as JavaScript Detections (an
inline script the CSP forbids by design), Rocket Loader or email
obfuscation, and the browser console fills up with CSP violations for
markup the application never sent. `no-transform` switches those edge
rewrites off at the source, so pages reach the browser byte-for-byte as the
service produced them. Entry pages use `no-cache, no-transform`, the share
page and API answers `no-store, no-transform`, and hashed build assets keep
their one-year `immutable` cache plus `no-transform`.

After deploying behind a CDN, verify the deployment: `curl -sI` on the
entry page must show `Cache-Control` with `no-transform` and a CSP
containing the two Cloudflare domains but no `unsafe-inline` in
`script-src`; the injected JavaScript Detections marker
(`challenge-platform`) must be gone from the HTML; and the browser console
on `/` and on a `/share/<id>` page must show zero CSP violations and zero
JavaScript errors while analytics requests still load normally.

## Deployment

Production runs as a Docker Compose stack (PostgreSQL plus the application
container) behind a reverse proxy. Sanitized templates and a step-by-step
guide live in [deploy/README.md](deploy/README.md): the compose file, an
annotated `.env` template and a Caddy snippet. CI publishes images to
`ghcr.io/ety001/agent-context-share` tagged with the immutable short commit
SHA (`sha-<7 chars>`) plus a rolling `latest`; deployments pin a `sha-` tag
and roll back by pinning the previous one.

## License

Released under the MITNC-1.0 license (SPDX: `LicenseRef-MITNC-1.0`); see
[LICENSE](LICENSE).
