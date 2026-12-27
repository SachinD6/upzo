-- Upzo Core Schema (PostgreSQL 16+ with optional TimescaleDB support)
-- Migrations run idempotently on startup via internal/store/migrate.go.
-- Note: TimescaleDB-specific calls are guarded so vanilla Postgres also boots cleanly for tests.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS timescaledb;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'TimescaleDB extension not available; falling back to standard PostgreSQL tables.';
END $$;

-- ---------------------------------------------------------------------------
-- Identity & Auth (self-hosted, zero external auth SaaS)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin', 'member')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash  BYTEA PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS api_keys (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    prefix      TEXT NOT NULL,
    key_hash    BYTEA NOT NULL UNIQUE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    last_used   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Probe Nodes (global or private VPC agents)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS probes (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name          TEXT NOT NULL UNIQUE,
    region        TEXT NOT NULL,
    is_private    BOOLEAN NOT NULL DEFAULT false,
    token_hash    BYTEA UNIQUE,
    version       TEXT NOT NULL DEFAULT '',
    last_seen_at  TIMESTAMPTZ,
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_probes_region ON probes(region);

-- ---------------------------------------------------------------------------
-- Monitors
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS monitors (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              TEXT NOT NULL UNIQUE,
    name              TEXT NOT NULL,
    type              TEXT NOT NULL CHECK (type IN ('http', 'tcp', 'dns', 'tls', 'heartbeat')),
    target            TEXT NOT NULL,
    method            TEXT NOT NULL DEFAULT 'GET',
    headers           JSONB NOT NULL DEFAULT '{}'::jsonb,
    body              TEXT NOT NULL DEFAULT '',
    interval_seconds  INT NOT NULL DEFAULT 60 CHECK (interval_seconds >= 5),
    timeout_ms        INT NOT NULL DEFAULT 10000 CHECK (timeout_ms >= 500 AND timeout_ms <= 60000),
    assertions        JSONB NOT NULL DEFAULT '{"status_codes":[200]}'::jsonb,
    regions           TEXT[] NOT NULL DEFAULT ARRAY['default'],
    quorum_threshold  INT NOT NULL DEFAULT 1 CHECK (quorum_threshold >= 1),
    failure_threshold INT NOT NULL DEFAULT 2 CHECK (failure_threshold >= 1),
    recovery_threshold INT NOT NULL DEFAULT 2 CHECK (recovery_threshold >= 1),
    follow_redirects  BOOLEAN NOT NULL DEFAULT true,
    verify_tls        BOOLEAN NOT NULL DEFAULT true,
    dns_record_type   TEXT NOT NULL DEFAULT 'A',
    dns_expected      TEXT NOT NULL DEFAULT '',
    tls_warn_days     INT NOT NULL DEFAULT 14,
    heartbeat_token   TEXT UNIQUE,
    tags              TEXT[] NOT NULL DEFAULT '{}',
    status            TEXT NOT NULL DEFAULT 'unknown'
                      CHECK (status IN ('up', 'degraded', 'down', 'paused', 'maintenance', 'unknown')),
    paused            BOOLEAN NOT NULL DEFAULT false,
    consecutive_failures  INT NOT NULL DEFAULT 0,
    consecutive_successes INT NOT NULL DEFAULT 0,
    last_checked_at   TIMESTAMPTZ,
    last_latency_ms   INT,
    last_error        TEXT NOT NULL DEFAULT '',
    last_tls_expiry   TIMESTAMPTZ,
    next_run_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    lease_owner       TEXT,
    lease_until       TIMESTAMPTZ,
    lease_fence       BIGINT NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_monitors_schedule
    ON monitors(next_run_at)
    WHERE paused = false;
CREATE INDEX IF NOT EXISTS idx_monitors_status ON monitors(status);
CREATE INDEX IF NOT EXISTS idx_monitors_lease ON monitors(lease_until) WHERE lease_owner IS NOT NULL;

-- Track per-region latest state for quorum evaluation
CREATE TABLE IF NOT EXISTS monitor_region_state (
    monitor_id     UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    region         TEXT NOT NULL,
    ok             BOOLEAN NOT NULL,
    status_code    INT NOT NULL DEFAULT 0,
    latency_ms     INT NOT NULL DEFAULT 0,
    dns_ms         INT NOT NULL DEFAULT 0,
    tcp_ms         INT NOT NULL DEFAULT 0,
    tls_ms         INT NOT NULL DEFAULT 0,
    ttfb_ms        INT NOT NULL DEFAULT 0,
    transfer_ms    INT NOT NULL DEFAULT 0,
    tls_expiry     TIMESTAMPTZ,
    error_message  TEXT NOT NULL DEFAULT '',
    checked_at     TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (monitor_id, region)
);

-- ---------------------------------------------------------------------------
-- Time-Series Check Results (TimescaleDB hypertable when available)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS check_results (
    time          TIMESTAMPTZ NOT NULL,
    monitor_id    UUID NOT NULL,
    region        TEXT NOT NULL,
    ok            BOOLEAN NOT NULL,
    status_code   INT NOT NULL DEFAULT 0,
    latency_ms    INT NOT NULL DEFAULT 0,
    dns_ms        INT NOT NULL DEFAULT 0,
    tcp_ms        INT NOT NULL DEFAULT 0,
    tls_ms        INT NOT NULL DEFAULT 0,
    ttfb_ms       INT NOT NULL DEFAULT 0,
    transfer_ms   INT NOT NULL DEFAULT 0,
    tls_expiry    TIMESTAMPTZ,
    error_message TEXT NOT NULL DEFAULT '',
    -- Only populated on failures or state changes to save storage:
    meta          JSONB
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
        PERFORM create_hypertable(
            'check_results',
            'time',
            chunk_time_interval => INTERVAL '1 day',
            if_not_exists => true
        );
        ALTER TABLE check_results SET (
            timescaledb.compress,
            timescaledb.compress_segmentby = 'monitor_id, region',
            timescaledb.compress_orderby = 'time DESC'
        );
        PERFORM add_compression_policy('check_results', INTERVAL '7 days', if_not_exists => true);
        PERFORM add_retention_policy('check_results', INTERVAL '90 days', if_not_exists => true);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_check_results_monitor_time
    ON check_results(monitor_id, time DESC);
CREATE INDEX IF NOT EXISTS idx_check_results_monitor_region_time
    ON check_results(monitor_id, region, time DESC);

-- Hourly rollup table for fast 90-day uptime bars on dashboard & status pages
CREATE TABLE IF NOT EXISTS monitor_hourly_rollups (
    bucket        TIMESTAMPTZ NOT NULL,
    monitor_id    UUID NOT NULL,
    total_checks  INT NOT NULL DEFAULT 0,
    ok_checks     INT NOT NULL DEFAULT 0,
    avg_latency_ms FLOAT8 NOT NULL DEFAULT 0,
    p95_latency_ms FLOAT8 NOT NULL DEFAULT 0,
    min_latency_ms INT NOT NULL DEFAULT 0,
    max_latency_ms INT NOT NULL DEFAULT 0,
    PRIMARY KEY (monitor_id, bucket)
);
CREATE INDEX IF NOT EXISTS idx_rollups_bucket ON monitor_hourly_rollups(bucket DESC);

-- ---------------------------------------------------------------------------
-- Distributed Scheduler Leases (with fencing tokens for split-brain safety)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS scheduler_leases (
    name         TEXT PRIMARY KEY,
    owner        TEXT NOT NULL,
    fence_token  BIGINT NOT NULL DEFAULT 1,
    expires_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Postgres-backed fallback Queue (used in Lite mode when NATS is disabled)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS task_queue (
    id          BIGSERIAL PRIMARY KEY,
    topic       TEXT NOT NULL,
    payload     BYTEA NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_by   TEXT,
    locked_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_task_queue_poll
    ON task_queue(topic, available_at, id)
    WHERE locked_by IS NULL;

-- ---------------------------------------------------------------------------
-- Incidents & Updates
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS incidents (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    monitor_id  UUID REFERENCES monitors(id) ON DELETE SET NULL,
    title       TEXT NOT NULL,
    summary     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'investigating'
                CHECK (status IN ('investigating', 'identified', 'monitoring', 'resolved')),
    severity    TEXT NOT NULL DEFAULT 'major'
                CHECK (severity IN ('minor', 'major', 'critical')),
    source      TEXT NOT NULL DEFAULT 'auto' CHECK (source IN ('auto', 'manual')),
    public      BOOLEAN NOT NULL DEFAULT true,
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by TEXT NOT NULL DEFAULT '',
    evidence    JSONB NOT NULL DEFAULT '{}'::jsonb,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_incidents_status ON incidents(status, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_incidents_monitor ON incidents(monitor_id, started_at DESC);

CREATE TABLE IF NOT EXISTS incident_updates (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id  UUID NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    status       TEXT NOT NULL CHECK (status IN ('investigating', 'identified', 'monitoring', 'resolved')),
    message      TEXT NOT NULL,
    author       TEXT NOT NULL DEFAULT 'system',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_incident_updates_inc ON incident_updates(incident_id, created_at ASC);

-- ---------------------------------------------------------------------------
-- Maintenance Windows
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS maintenance_windows (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title       TEXT NOT NULL,
    message     TEXT NOT NULL DEFAULT '',
    monitor_ids UUID[] NOT NULL DEFAULT '{}',
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);
CREATE INDEX IF NOT EXISTS idx_maintenance_range ON maintenance_windows(starts_at, ends_at);

-- ---------------------------------------------------------------------------
-- Notification Channels & Idempotent Alert Outbox
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notification_channels (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    type        TEXT NOT NULL CHECK (type IN ('telegram', 'discord', 'slack', 'webhook', 'email')),
    config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    events      TEXT[] NOT NULL DEFAULT ARRAY['down', 'recovered', 'degraded', 'tls_expiring'],
    enabled     BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS monitor_channels (
    monitor_id  UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    channel_id  UUID NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
    PRIMARY KEY (monitor_id, channel_id)
);

CREATE TABLE IF NOT EXISTS alert_deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key  TEXT NOT NULL UNIQUE,
    channel_id       UUID REFERENCES notification_channels(id) ON DELETE SET NULL,
    incident_id      UUID REFERENCES incidents(id) ON DELETE SET NULL,
    monitor_id       UUID REFERENCES monitors(id) ON DELETE SET NULL,
    event            TEXT NOT NULL,
    payload          JSONB NOT NULL DEFAULT '{}'::jsonb,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts         INT NOT NULL DEFAULT 0,
    last_error       TEXT NOT NULL DEFAULT '',
    sent_at          TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_status ON alert_deliveries(status, created_at ASC);

-- ---------------------------------------------------------------------------
-- Public Status Pages & Subscribers
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS status_pages (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          TEXT NOT NULL UNIQUE,
    title         TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    custom_domain TEXT UNIQUE,
    logo_url      TEXT NOT NULL DEFAULT '',
    accent_color  TEXT NOT NULL DEFAULT '#0D9488',
    theme         TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    is_public     BOOLEAN NOT NULL DEFAULT true,
    password_hash TEXT NOT NULL DEFAULT '',
    show_latency  BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS status_page_groups (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status_page_id  UUID NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    position        INT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS status_page_monitors (
    status_page_id  UUID NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    group_id        UUID REFERENCES status_page_groups(id) ON DELETE SET NULL,
    monitor_id      UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    display_name    TEXT NOT NULL DEFAULT '',
    position        INT NOT NULL DEFAULT 0,
    PRIMARY KEY (status_page_id, monitor_id)
);

CREATE TABLE IF NOT EXISTS status_subscribers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status_page_id  UUID NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    type            TEXT NOT NULL CHECK (type IN ('email', 'webhook')),
    target          TEXT NOT NULL,
    verified        BOOLEAN NOT NULL DEFAULT true,
    unsubscribe_token TEXT NOT NULL UNIQUE DEFAULT encode(gen_random_bytes(16), 'hex'),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (status_page_id, type, target)
);

-- ---------------------------------------------------------------------------
-- App Settings (single-row / kv for Telegram polling, global mute, etc.)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS settings (
    key         TEXT PRIMARY KEY,
    value       JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
