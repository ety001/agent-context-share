# Deployment

Production runs the server and its PostgreSQL database as a Docker Compose
stack behind a reverse proxy (Caddy in the reference setup). This directory
holds sanitized, ready-to-adapt templates:

| File | Purpose |
|------|---------|
| `docker-compose.yaml` | Two-service stack: `db` (`postgres:17-alpine`, data bind-mounted to `./pgdata`) and `acs` (the application image, published on host loopback `127.0.0.1:8080` only) |
| `.env.example` | All `ACS_*` variables plus database credentials; copy to `.env` and fill in |
| `caddy.snippet` | Reverse-proxy integration: global `trusted_proxies` for CDN edges and a TLS site block |

## Build the image

The image is a multi-stage build (frontend with pnpm, then a static Go binary
with the frontend and the distributable skill embedded via `go:embed`,
runtime `distroless/static`):

```bash
docker build -t agent-context-share:local .
```

CI publishes built images to `ghcr.io/ety001/agent-context-share` on every
push to the default branch, tagged with the immutable short commit SHA
(`sha-<7 chars>`) plus a rolling `latest`. Pin deployments to a `sha-` tag in
`.env` (`ACS_IMAGE_TAG`) so updates and rollbacks are explicit.

> After the first publish, set the GHCR package visibility to public (or
> provide registry credentials to the deploying host) so `docker compose
> pull` works without a login.

## Run the stack

```bash
cd deploy
cp .env.example .env     # then edit: image tag, domain, database password
docker compose up -d
docker compose ps        # both services; db reports healthy
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
```

Checklist for `.env`:

- `ACS_IMAGE_TAG` — the `sha-<short sha>` tag to run.
- `POSTGRES_PASSWORD` — a generated secret; the same value must be embedded
  in `ACS_DATABASE_URL`.
- `ACS_BASE_URL` — the public URL; share links are built from it and HSTS is
  enabled when it is https.
- `ACS_GA_ID` — optional analytics measurement ID; empty disables analytics.

The database directory `./pgdata` is a bind mount and survives
`docker compose down && docker compose up -d`; it must never be committed
(the repository `.gitignore` excludes `deploy/pgdata/`).

## Reverse proxy

TLS terminates at the proxy in front of `127.0.0.1:8080`; see
`caddy.snippet` for the two pieces:

1. A global options block with `trusted_proxies` set to the CDN/edge ranges.
   Without it, a proxied site forwards the edge IP as the client address and
   the per-IP rate limiter treats all visitors as one client.
2. A site block serving TLS and reverse-proxying to the loopback port.

## Update

```bash
# pick the new image tag published by CI
edit .env                # ACS_IMAGE_TAG=sha-<new short sha>
docker compose pull
docker compose up -d --remove-orphans
```

## Rollback

Set `ACS_IMAGE_TAG` back to the previous `sha-` tag and run
`docker compose up -d`. Old images remain on the host unless pruned. The
database schema is migrated automatically at startup; data in `./pgdata`
is kept.

## Teardown

```bash
docker compose stop      # stop, keep containers and data
docker compose down      # remove containers, keep ./pgdata
```
