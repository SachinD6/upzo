# Changelog

All notable changes to Upzo are documented here. The project follows [Semantic Versioning](https://semver.org/).

## [0.1.0] - 2026-12-27

Initial public release.

### Added

- Go monitoring engine for HTTP(S), TCP, DNS, TLS, and heartbeat checks with DNS/TCP/TLS/TTFB/transfer timing breakdown.
- Multi-region quorum evaluation with failure and recovery thresholds, latency degradation, maintenance suppression, and stale region filtering.
- PostgreSQL and TimescaleDB persistence with batched `pgx.CopyFrom` writes, hourly rollups, and 90-day uptime history.
- Pluggable queue interface with Postgres `SKIP LOCKED`, NATS JetStream, and in-memory backends.
- Lease-based scheduler and durable queue acknowledgement after writer flush.
- Alert delivery to Telegram (inline Acknowledge and Mute buttons), Discord, Slack, HMAC-signed webhooks, and SMTP email.
- Public status pages with stale-while-revalidate cache, ETag, incident and maintenance timelines, RSS, SVG badges, custom domains, password protection, theme and accent branding, and verified email or webhook subscribers.
- Remote private probe agent (`--probe-agent`) with scoped probe tokens.
- Next.js dashboard with monitors, incidents, maintenance, channels, status pages, YAML config sync, API keys, and probe management.
- Docker Compose easy mode and distributed scale mode, Prometheus metrics, OpenTelemetry support, and Grafana dashboard.
