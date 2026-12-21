-- Initial schema: shares plus rate-limit counters and migration bookkeeping.
-- Applied by the built-in migrator; applied versions are recorded in
-- schema_migrations so repeated runs are no-ops.

CREATE TABLE shares (
    id          TEXT PRIMARY KEY,         -- 8-character base62 identifier
    content     TEXT NOT NULL,            -- markdown source (<= ACS_MAX_CONTENT_BYTES bytes)
    title       TEXT NOT NULL DEFAULT '', -- <= 200 runes; derived or client-provided
    ip_hash     TEXT NOT NULL DEFAULT '', -- keyed hash prefix of the client IP; never the raw IP
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL      -- fixed at creation = created_at + ACS_SHARE_TTL
);

CREATE INDEX shares_expires_idx ON shares (expires_at);

-- One row per (client IP hash, UTC hour bucket) counting creations.
CREATE TABLE rate_ip_hourly (
    ip_hash   TEXT NOT NULL,
    bucket    TIMESTAMPTZ NOT NULL,       -- start of the UTC hour bucket
    count     INTEGER NOT NULL,
    PRIMARY KEY (ip_hash, bucket)
);

-- One row per UTC calendar day counting global creations.
CREATE TABLE rate_daily (
    day    DATE PRIMARY KEY,
    count  INTEGER NOT NULL
);

-- Migration bookkeeping used by the built-in migrator.
CREATE TABLE schema_migrations (
    version    INTEGER PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
