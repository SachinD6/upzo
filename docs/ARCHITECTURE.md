# Upzo Architecture

Upzo is designed around one rule: **30-second self-hosting for humans, horizontal distributed scale for real workloads.**

## Topology: One Binary, Two Deployment Modes

The Go backend (`cmd/upzo`) compiles to a single static binary controlled by `--role`:

- **Easy Mode (`--role=all`, `docker compose up`):** Runs API, scheduler, probe worker, batched writer, consensus engine, and alerter inside one container backed by PostgreSQL/TimescaleDB. Zero external queue required.
- **Scale Mode (`docker compose -f docker-compose.scale.yml up`):** Splits the exact same binary into horizontally scalable services connected over **NATS JetStream**.

```mermaid
flowchart LR
    subgraph Schedulers["Scheduler Fleet (Lease + Fencing)"]
        S1[scheduler-1]
        S2[scheduler-2]
    end

    subgraph Bus["Queue Interface (Postgres SKIP LOCKED | NATS JetStream)"]
        TQ[(upzo.tasks.region)]
        RQ[(upzo.results)]
        AQ[(upzo.alerts)]
    end

    subgraph Probes["Stateless Go Probe Fleet"]
        P1[probe us-east-1]
        P2[probe eu-central-1]
        P3[probe ap-south-1]
    end

    subgraph Core["Ingestion & Consensus"]
        W["Batched COPY + Batch Writer"]
        C["Quorum Consensus + Anti-Flap"]
        A["Idempotent Alerter"]
    end

    subgraph Storage["Storage & Edge"]
        DB[(TimescaleDB / Postgres)]
        API["Go API + SWR Cache"]
        WEB["Next.js Dashboard & Status Page"]
    end

    S1 & S2 --> TQ
    TQ --> P1 & P2 & P3
    P1 & P2 & P3 --> RQ
    RQ --> W
    W -->|"pgx.CopyFrom / UNNEST"| DB
    W --> C
    C --> DB
    C --> AQ
    AQ --> A
    A -->|"Telegram / PagerDuty / Opsgenie / Discord / Slack / Webhook / SMTP"| EXT((Operators))
    DB --> API
    API --> WEB
```

## Database Schema & Migrations

Embedded SQL migrations live in `migrations/` and run in order at startup:

| Migration | Scope |
| --- | --- |
| `001_init.sql` | Core tables: `users`, `monitors`, `check_results` hypertable, `monitor_region_state`, `monitor_hourly_rollups`, `incidents`, `maintenance_windows`, `notification_channels`, `alert_deliveries`, `status_pages`, `status_subscribers`, `probes`, `api_keys` |
| `002_routing_maintenance.sql` | Recurring maintenance windows (`daily`, `weekly`) and `pagerduty` / `opsgenie` notification channel types |
| `003_auth.sql` | Team roles (`admin`, `member`, `viewer`), TOTP columns on `users`, and `two_fa_pending_logins` |
| `004_monitor_ping_domain_heartbeat_grace.sql` | `ping` and `domain` monitor types, `heartbeat_grace_seconds`, and `domain_expiring` default channel event |

## Key Engineering Decisions

### 1. Lease-based Distributed Scheduling with Fencing Tokens
Multiple scheduler replicas poll due monitors using atomic `FOR UPDATE SKIP LOCKED` updates that acquire a time-bounded lease, increment `lease_fence`, and advance `next_run_at` with deterministic jitter so large monitor fleets do not stampede simultaneously. If a scheduler node crashes, its lease expires and surviving replicas take over cleanly.

### 2. Pluggable Queue Interface (`internal/queue`)
All components communicate through a minimal `Queue` interface:
- **Postgres (`SKIP LOCKED`)** keeps easy mode to two containers (`postgres` + `upzo` + `web`).
- **NATS JetStream** unlocks durable region-scoped consumer groups, backpressure, explicit ack/nak retries, and horizontal fan-out in scale mode.
- **In-memory** supports fast unit tests and isolated benchmarks.

### 3. Batched Binary `COPY` Writes + Failure-Only Metadata
Healthy `200 OK` checks write only compact scalar columns (timestamp, monitor ID, region, status code, DNS/TCP/TLS/TTFB/transfer durations). Headers, response snippets, and failure evidence JSON are recorded **only on failure**. In `internal/writer`, the writer micro-batches results in memory, flushes raw rows to `check_results` via PostgreSQL binary `COPY` (`pgx.CopyFrom`), and applies single-query bulk `UNNEST` upserts to `monitor_region_state` and `monitor_hourly_rollups` to minimize DB round-trips and row-lock contention. Flushed results are dispatched to consensus across a monitor-sharded parallel worker pool (`WRITER_EVAL_CONCURRENCY`, default 16) that preserves strict per-monitor ordering while acknowledging queue messages only after persistence and evaluation complete.

### 4. Multi-Region Quorum, Seven Check Types & Anti-Flapping
`internal/probe` executes seven monitor types: `http` (with JSON/body assertions and `httptrace` timings), `tcp`, `dns`, `tls`, `ping` (ICMP echo), `domain` (RDAP expiration lookup), and inbound `heartbeat` checks (`GET`/`POST /api/v1/heartbeat/{token}` with `heartbeat_grace_seconds`, defaulting to half the interval when `0`).

A single transient packet drop from one region should never wake an engineer at 3am. `internal/consensus` runs a deterministic `EvaluateQuorum` state machine over fresh rows in `monitor_region_state`, ignores stale regions, requires `N-of-M` (`quorum_threshold`) failing regions plus `failure_threshold` consecutive checks before opening an incident, and suppresses alerts during active one-shot, daily, or weekly maintenance windows.

### 5. Idempotent Alerting, Routing & Telegram Long-Polling
Every alert dispatch writes/checks a deterministic `idempotency_key` (`incident:<id>:<event>:<channel_id>`) in `alert_deliveries`, preventing duplicate notifications across retries or restarts. Supported channels cover Telegram, PagerDuty (Events API v2 trigger on `down`, resolve on `recovered`), Opsgenie (Alert API create on `down`, close on `recovered`), Discord, Slack, HMAC-signed webhooks, and SMTP email. Default events are `down`, `recovered`, `degraded`, `tls_expiring`, and `domain_expiring`.

Telegram notifications include inline **Acknowledge**, **Mute 1h**, and quick incident status buttons (**Investigating**, **Identified**, **Monitoring**) powered by outbound long-polling (`getUpdates`), so interactive updates work even on private localhost instances without public HTTPS.

### 6. Team Roles & TOTP Two-Factor Authentication
Auth middleware enforces three roles on dashboard endpoints: `admin` (full access including `/users`, API keys, and probe tokens), `member` (monitor/incident/channel operations, no user or token administration), and `viewer` (read-only access plus own logout and 2FA setup). TOTP 2FA uses RFC 6238 6-digit codes stored with pending login tokens in `two_fa_pending_logins` until verified.

### 7. Bulk Import & Two-Way Config Sync
`POST /api/v1/monitors/import` accepts bulk JSON (`{ "monitors": [...] }`) or YAML payloads, skips existing slugs, and returns per-item errors alongside created monitors. `GET/POST /api/v1/config/yaml` provides two-way `upzo.yaml` sync for monitors and status pages while keeping channel secrets redacted on export.

### 8. Edge-Resilient Public Status Pages
`GET /api/v1/public/status/{slug}` sits behind an in-memory stale-while-revalidate cache emitting `ETag` (`304 Not Modified`) and `X-Upzo-Cache: HIT|MISS|STALE`. If PostgreSQL momentarily drops or restarts, visitors still receive the last known good status page flagged `stale: true` rather than a `500` error.

Password-protected pages use a signed `HttpOnly` cookie bound to the page slug and current password hash. Changing the password invalidates existing access cookies. Custom domains are resolved through the public domain lookup endpoint, and the Next.js proxy rewrites matching hosts to `/status/{slug}`.

### 9. Remote Private Probe Agents
A probe created in Settings receives a one-time token whose SHA-256 hash is stored in `probes`. An agent started with `--probe-agent` polls `/api/v1/probe-agent/monitors` with that token, runs the same Go probe runner locally, and posts results to `/api/v1/probe-agent/results`. The API validates the token and region, then publishes the result through the queue so consensus and alerting behave identically to built-in probes. The scheduler skips queue dispatch for regions that have private probes.

### 10. Verified Status Page Subscribers
Status page subscribers are stored with a verification token. Webhook subscriptions must answer a verification POST with 2xx; subscriber webhook clients reject private, loopback, link-local, and carrier-grade NAT addresses unless `UPZO_ALLOW_PRIVATE_SUBSCRIBERS=true`. Email subscriptions stay unverified until the confirmation link is opened. Incident creation, updates, and resolution notify verified subscribers of public pages that include the affected monitors. Every email includes an unsubscribe link.

## Benchmarks
Run reproducible local benchmarks with `cmd/bench`:

```bash
# Terminal 1: mock target server with 15ms latency and 1% failure rate
make bench-target

# Terminal 2: concurrent probe load generator
make bench-load
```
