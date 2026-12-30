# Upzo REST API Contract

Base URL (local dev / Docker): `http://localhost:8080/api/v1`  
Public endpoints require no auth. Protected endpoints accept either an `upzo_session` HttpOnly cookie or `Authorization: Bearer <api_key>`.

---

## Health & Observability
- `GET /healthz` → `{ "status": "ok", "queue": "postgres|nats", "role": "all", "version": "0.1.0" }`
- `GET /readyz` → `200` when DB & queue are reachable, else `503`
- `GET /metrics` → Prometheus exposition format

## Auth
- `GET /api/v1/auth/setup` → `{ "needs_setup": bool }`
- `POST /api/v1/auth/setup` → `{ "email", "name", "password" }` (only valid when 0 users exist) → sets cookie, returns `{ "user" }`
- `POST /api/v1/auth/login` → `{ "email", "password" }` → sets cookie, returns `{ "user" }`, unless the user has 2FA enabled: then no cookie is set and the response is `{ "needs_2fa": true, "pending_token": "..." }`
- `POST /api/v1/auth/logout` → clears cookie
- `GET /api/v1/auth/me` → `{ "user" }` or `401`; `user` includes `role` and `totp_enabled`
- `POST /api/v1/auth/2fa/setup` (auth required) → generates a pending TOTP secret for the current user → `{ "secret", "otpauth_url" }`
- `POST /api/v1/auth/2fa/enable` (auth required) → `{ "code" }` confirms the pending secret → `{ "ok": true, "totp_enabled": true }` or `401`
- `POST /api/v1/auth/2fa/disable` (auth required) → `{ "code" }` turns 2FA off → `{ "ok": true, "totp_enabled": false }` or `401`
- `POST /api/v1/auth/2fa/verify` → `{ "pending_token", "code" }` completes a 2FA login → sets cookie, returns `{ "user" }` or `401`; rate-limited like login

### Roles
One middleware runs after authentication on all dashboard endpoints. `admin` may do everything. `member` may do everything except manage users (any method on `/users`) and create/delete API keys or probe tokens (non-GET on `/api-keys` and `/probes`). `viewer` is read-only: GET/HEAD/OPTIONS only (and no `/users` access at all), except `POST /auth/logout` and the viewer's own `POST /auth/2fa/setup|enable|disable`. Violations return `403`. Unknown roles are treated as read-only.

### Users (admin only)
- `GET /api/v1/users` → `{ "users": User[] }`
- `POST /api/v1/users` → `{ "email", "name", "password", "role": "admin|member|viewer" }` (`role` defaults to `member`) → `201 { "user" }` or `409` on duplicate email
- `DELETE /api/v1/users/{id}` → `204`, or `409` when deleting the last remaining admin

## Dashboard Overview
- `GET /api/v1/overview` → `OverviewStats` + `recent_incidents[]` + `slowest_monitors[]`

## Monitors
Monitor types: `http`, `tcp`, `dns`, `tls`, `heartbeat`, `ping`, `domain`. Heartbeat monitors use `heartbeat_grace_seconds` (0 defaults to half the interval of extra grace).

- `GET /api/v1/monitors?status=&tag=&q=` → `{ "monitors": Monitor[] }`
- `POST /api/v1/monitors` → body: monitor create payload → `201 Monitor`
- `POST /api/v1/monitors/import` → create monitors in bulk. JSON body: `{ "monitors": [MonitorPayload, ...] }`. Also accepts an `upzo.yaml` document when `Content-Type` is YAML or `format=yaml` (query or JSON field, with optional `yaml` string). Existing slugs are skipped. Response: `{ "created": Monitor[], "errors": [{ "index", "slug", "error" }] }`. Auth required (admin or member).
- `GET /api/v1/monitors/{id}` → `{ "monitor": Monitor, "regions": RegionState[], "bars": DailyBar[], "rollups": RollupPoint[], "recent_results": CheckResult[], "incidents": Incident[] }`
- `PUT /api/v1/monitors/{id}` → updates monitor → `Monitor`
- `DELETE /api/v1/monitors/{id}` → `204`
- `POST /api/v1/monitors/{id}/pause` → toggles/sets `{ "paused": bool }` → `Monitor`
- `POST /api/v1/monitors/{id}/check` → triggers immediate out-of-band check → `CheckResult`
- `POST /api/v1/heartbeat/{token}` (and `GET`) → public inbound ping for heartbeat/cron monitors → `{ "ok": true }`

## Incidents
- `GET /api/v1/incidents?status=` → `{ "incidents": Incident[] }`
- `POST /api/v1/incidents` → create manual incident → `201 Incident`
- `GET /api/v1/incidents/{id}` → `Incident` (with `updates[]`)
- `POST /api/v1/incidents/{id}/updates` → `{ "status", "message" }` → `Incident`
- `POST /api/v1/incidents/{id}/ack` → `{ "by"?: string }` → `Incident`

## Maintenance Windows
- `GET /api/v1/maintenance` → `{ "windows": MaintenanceWindow[] }`
- `POST /api/v1/maintenance` → create window → `201 MaintenanceWindow`. Optional `recurrence`: `""` (one-shot), `"daily"` (repeat every 24h from `starts_at` for the same duration), or `"weekly"` (every 7d).
- `DELETE /api/v1/maintenance/{id}` → `204`

## Notification Channels
- `GET /api/v1/channels` → `{ "channels": NotificationChannel[] }`
- `POST /api/v1/channels` → create channel → `201 NotificationChannel`. Types: `telegram`, `discord`, `slack`, `webhook`, `email`, `pagerduty` (`config.routing_key`; trigger on down, resolve on recovered), `opsgenie` (`config.api_key`; create on down, close on recovered).
- `PUT /api/v1/channels/{id}` → update channel → `NotificationChannel`
- `DELETE /api/v1/channels/{id}` → `204`
- `POST /api/v1/channels/{id}/test` → sends real test notification → `{ "ok": bool, "error"?: string }`

## Status Pages (Admin)
- `GET /api/v1/status-pages` → `{ "pages": StatusPage[] }`
- `POST /api/v1/status-pages` → create/configure status page → `201 StatusPage`
- `PUT /api/v1/status-pages/{id}` → update branding, groups, monitors, password (`password: ""` removes it) → `StatusPage`
- `DELETE /api/v1/status-pages/{id}` → `204`

## Public Status Page (Edge-Cached, ETag, Stale-While-Revalidate)
- `GET /api/v1/public/status/{slug}` → `PublicStatusPayload` (supports `If-None-Match` → `304`, returns `X-Upzo-Cache: HIT|MISS|STALE`; returns `401` for password-protected pages until unlocked)
- `POST /api/v1/public/status/{slug}/unlock` → `{ "password": "..." }` → sets a signed `HttpOnly` access cookie valid for 12 hours (`200` or `401`)
- `POST /api/v1/public/status/{slug}/subscribe` → `{ "type": "email|webhook", "target": "..." }` → `{ "ok": true, "verification": "email_sent|webhook_verified|already_verified" }`
  - Webhook targets receive a verification POST and must answer with a 2xx status. Private and loopback targets are rejected unless `UPZO_ALLOW_PRIVATE_SUBSCRIBERS=true`.
  - Email targets receive a confirmation link through SMTP. Pending email subscribers are marked verified only after the link is opened.
- `GET /api/v1/public/status/confirm?token=...` → confirms an email subscription and redirects to the status page
- `GET /api/v1/public/status/unsubscribe?token=...` → removes a subscription and redirects to the status page
- `GET /api/v1/public/status/{slug}/rss.xml` → RSS 2.0 feed of incidents and maintenance (respects page password access)
- `GET /api/v1/public/badge/{monitorSlug}.svg` → SVG uptime badge (`up | 99.98%`)
- `GET /api/v1/public/custom-domain?domain=...` → `{ "slug": "..." }` when a public status page uses that custom domain; also used by Caddy on-demand TLS

## Probes, Tokens & Remote Probe Agent
- `GET /api/v1/probes` → `{ "probes": ProbeNode[] }`
- `POST /api/v1/probes` → `{ "name", "region", "is_private" }` → `{ "probe": ProbeNode, "token": "upz_probe_..." }` (token shown once)
- `DELETE /api/v1/probes/{id}` → `204`
- `GET /api/v1/probe-agent/monitors` → requires `Authorization: Bearer upz_probe_...`; returns `{ "region", "probe_id", "monitors": Monitor[] }` for non-paused monitors assigned to the probe region and refreshes the probe heartbeat
- `POST /api/v1/probe-agent/results` → requires the probe token; accepts a `CheckResult`, validates that the monitor uses the probe region, and enqueues the result for the writer and consensus engine

## API Keys
- `GET /api/v1/api-keys` → `{ "keys": [{ id, name, prefix, last_used, created_at }] }`
- `POST /api/v1/api-keys` → `{ "name" }` → `{ "key": { ... }, "token": "upz_key_..." }`
- `DELETE /api/v1/api-keys/{id}` → `204`

## Config-as-Code (Two-Way YAML Sync)
- `GET /api/v1/config/yaml` → `text/yaml` export of monitors, channels (redacted), and status pages
- `POST /api/v1/config/yaml` → validates & upserts YAML payload → `{ "monitors_synced": int, "status_pages_synced": int, "warnings": string[] }`

## Live Event Stream
- `GET /api/v1/events` → Server-Sent Events (`text/event-stream`) emitting `check_result`, `monitor_status`, `incident_updated` JSON payloads.
