<img src="docs/header.svg" alt="Upzo" width="100%">

[![CI](https://github.com/SachinD6/upzo/actions/workflows/ci.yml/badge.svg)](https://github.com/SachinD6/upzo/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-0D9488.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](https://go.dev)
[![Next.js](https://img.shields.io/badge/Next.js-16-111110.svg)](https://nextjs.org)
[![Docker Compose](https://img.shields.io/badge/Docker%20Compose-ready-2496ED.svg)](docker-compose.yml)

Upzo is an open-source uptime monitor and public status page you can self-host with Docker Compose. A small Go engine runs HTTP, TCP, DNS, TLS, and heartbeat checks, stores results in PostgreSQL and TimescaleDB, evaluates multi-region quorum, and sends alerts through Telegram, Discord, Slack, signed webhooks, and email. The dashboard and public status pages are built with Next.js.

## Highlights

- **Multi-region quorum checks.** A monitor can use any set of regions with `N-of-M` failure and recovery thresholds, latency degradation, maintenance suppression, and stale region filtering.
- **Detailed probe timings.** HTTP checks capture DNS, TCP, TLS, TTFB, and transfer phases with Go `net/http/httptrace`. Healthy checks store compact timings, and failure evidence is captured only when a check fails.
- **Actionable alerts.** Telegram messages include inline Acknowledge and Mute 1h buttons backed by Bot API long-polling. Discord, Slack, generic HMAC-signed webhooks, and SMTP email channels are also supported.
- **Public status pages.** Stale-while-revalidate cache with ETag, 90-day uptime bars, incident timelines, maintenance banners, RSS feed, SVG badges, custom domains, password protection, light/dark themes, accent colors, and verified email or webhook subscribers.
- **Remote private probes.** Generate a scoped probe token in Settings and run the lightweight agent inside a private VPC. The agent polls the control plane over HTTPS and needs no inbound ports or database access.
- **One binary, two modes.** Run every backend role in one container for self-hosting, or split `api`, `scheduler`, `probe`, `writer`, and `alerter` across a fleet with NATS JetStream.
- **Dashboard and config as code.** Manage monitors, incidents, maintenance, channels, status pages, API keys, and probe tokens in the UI, or sync monitors and status pages through `upzo.yaml`.
- **Built-in observability.** Prometheus metrics on every role, optional OpenTelemetry tracing, and a prebuilt Grafana dashboard for scale mode.

## Screenshots

| Dashboard | Public status page |
| --- | --- |
| <img src="docs/screenshot-dashboard.png" alt="Upzo dashboard overview" width="100%"> | <img src="docs/screenshot-status.png" alt="Upzo public status page" width="100%"> |

## Quickstart (local)

```bash
git clone https://github.com/SachinD6/upzo.git#main
cd upzo
docker compose up --build -d
```

- Dashboard: `http://localhost:3000` (the first visit creates your admin account)
- Public status pages: `http://localhost:3000/status/<slug>` (create one under **Status Pages**)
- Health and metrics: `http://localhost:8080/healthz` and `/metrics` (bound to localhost)

The stack starts empty by default (`SEED_DEMO=false`). Set `SEED_DEMO=true` to seed sample monitors, incidents, and history on a fresh database.

## Put it on your domain (HTTPS)

1. Point a DNS `A` record (for example `status.example.com`) at your server.
2. Set the domain and start the bundled Caddy profile:

```bash
echo 'UPZO_DOMAIN=status.example.com' > .env
docker compose --profile tls up -d --build
```

Caddy obtains and renews TLS certificates and proxies `/api/*` to the Go backend and everything else to the web app. Open `https://status.example.com`. With `UPZO_DOMAIN` set, `APP_BASE_URL` defaults to `https://$UPZO_DOMAIN` and `COOKIE_SECURE` defaults to `true`. Open ports `80` and `443`, and close `3000` if direct access is not needed.

### Custom status page domains

Set a custom domain on a status page (for example `status.acme.com`), point its DNS record at the same server, and run the `tls` profile. Caddy on-demand TLS asks Upzo before issuing a certificate and only allows domains configured on a public status page. The Next.js proxy rewrites requests on that host to the matching status page.

### Using your own reverse proxy or tunnel

Keep the default compose stack and route traffic to `http://localhost:3000` from Nginx, Caddy, Traefik, or Cloudflare Tunnel:

```bash
docker compose up -d
cloudflared tunnel --url http://localhost:3000
```

Set `APP_BASE_URL` to the public URL so RSS, confirmation links, and subscriber messages use it. If you only open Upzo on `localhost`, badge and status links only work on that machine.

## Using Upzo

1. **Add a monitor.** Open **Monitors -> New monitor**, enter a URL, host, or heartbeat job, choose an interval, and pick probe regions. Regions default to the online probes in your instance.
2. **Connect alerts.** Open **Channels -> Add channel**, select Telegram, Discord, Slack, webhook, or email, then send a test alert. Monitors without explicit channel selections route to every enabled channel.
3. **Publish a status page.** Open **Status Pages -> Create status page**, choose a slug, attach monitors in groups, and pick a theme and accent color. Optionally set a custom domain or an access password.
4. **Embed a badge.** Open a monitor and click **Badge SVG**, or paste this into your site:

```html
<a href="https://status.example.com/status/sxch" target="_blank" rel="noopener">
  <img src="https://status.example.com/api/v1/public/badge/sxch-dev.svg"
       alt="sxch.dev uptime" height="20" />
</a>
```

```markdown
![sxch.dev uptime](https://status.example.com/api/v1/public/badge/sxch-dev.svg)
```

The badge shows live status and 30-day uptime, cached for 30 seconds.

### Status page subscribers

Visitors can subscribe to updates from a public status page:

- **Webhook:** Upzo sends a verification POST to the URL. A 2xx response confirms the subscription. Private and loopback addresses are blocked by default. Set `UPZO_ALLOW_PRIVATE_SUBSCRIBERS=true` only for local development.
- **Email:** Upzo sends a confirmation link through SMTP. Subscribers receive updates only after confirming, and every message includes an unsubscribe link.
- **Password-protected pages:** protected pages require the status page password before viewing, subscribing, or reading the RSS feed.

## Remote VPC probes

1. Open **Settings -> Probes -> New probe**, enter a name and region, and enable **Private VPC probe**.
2. Copy the generated token. The token is shown once.
3. Build and run the agent on a host that can reach your Upzo URL:

```bash
docker build -f deploy/Dockerfile.backend -t upzo-agent https://github.com/SachinD6/upzo.git#main
docker run -d --restart=unless-stopped \
  -e UPZO_CONTROL_PLANE_URL="https://status.example.com" \
  -e UPZO_PROBE_TOKEN="upz_probe_..." \
  upzo-agent --probe-agent
```

The release workflow also publishes `ghcr.io/sachind6/upzo` and `ghcr.io/sachind6/upzo-web` on pushes to `main` and tags. Make the package visibility public in GitHub if you want to pull images from GHCR instead of building locally.

The agent polls `/api/v1/probe-agent/monitors` for monitors assigned to its region, runs checks locally, and uploads results to `/api/v1/probe-agent/results`. The scheduler skips queue dispatch for regions that have private probes. Create monitors with that region in the monitor editor. Once the agent stops polling, its probe is marked offline.

## Scale mode (distributed fleet)

```bash
docker compose -f docker-compose.scale.yml up --build -d
```

Starts:

- 2 lease-coordinated schedulers (`scheduler-1`, `scheduler-2`)
- NATS JetStream durable queues and consumer groups
- 3 regional probe services (`us-east-1`, `eu-central-1`, `ap-south-1`)
- Batched `pgx.CopyFrom` writer into TimescaleDB
- Idempotent alerter for Telegram, Discord, Slack, webhooks, and SMTP
- Prometheus (`:9090`) and a prebuilt Grafana dashboard (`:3001`)

The writer acknowledges queue messages only after the batch is persisted and consensus has run, so a crash does not silently drop buffered results.

## Config as code (`upzo.yaml`)

See [upzo.example.yaml](upzo.example.yaml). Export or sync from the `/config` page or REST API:

```bash
curl -X POST -H "Authorization: Bearer $UPZO_API_KEY" \
  --data-binary @upzo.yaml \
  http://localhost:8080/api/v1/config/yaml
```

YAML sync upserts monitors and status pages. Channels are exported in redacted form and are not overwritten by sync.

## Configuration

Copy [.env.example](.env.example) to `.env` to customize. Common variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `UPZO_DOMAIN` | unset | Domain for the `tls` Caddy profile; auto-sets `APP_BASE_URL` and `COOKIE_SECURE` |
| `POSTGRES_PASSWORD` | `upzo` | Change for any non-local deployment |
| `WEB_PORT` / `API_PORT` | `3000` / `8080` | Host ports for the web app and local API |
| `SEED_DEMO` | `false` | Seed sample monitors, incidents, and history on first boot |
| `APP_BASE_URL` | `http://localhost:3000` | Public base URL used in RSS, badge links, and subscriber messages |
| `COOKIE_SECURE` | `false` (`true` with `UPZO_DOMAIN`) | Mark session and status page cookies `Secure` |
| `TELEGRAM_POLL_ENABLED` | `true` | Long-poll Telegram for Ack and Mute buttons |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | unset | Global SMTP settings for email channels and email subscribers |
| `UPZO_ALLOW_PRIVATE_SUBSCRIBERS` | `false` | Allow subscriber webhooks to target private or loopback addresses |

## Development

Requirements: Go 1.26+, Node.js 24+, pnpm, and Docker for the full stack.

```bash
go test -race ./...          # Go unit tests
go vet ./...                 # Go static checks
pnpm --dir apps/web install  # install web dependencies
pnpm --dir apps/web exec tsc --noEmit
pnpm --dir apps/web lint
pnpm --dir apps/web build
```

Run the backend locally with `go run ./cmd/upzo` after starting PostgreSQL, or use `docker compose up --build`. Run the web app with `pnpm --dir apps/web dev`.

### Benchmarks

```bash
make bench-target   # terminal 1: mock target server
make bench-load     # terminal 2: measure checks/sec, p50/p95/p99 latency, heap MB
```

Sample loopback probe benchmark (`10,000` virtual monitors, `128` workers, `10ms ± 2ms` mock target, `1%` synthetic 503s, `5s`):

| Metric | Value |
| --- | --- |
| Total checks | 60,538 |
| Checks per second | **12,102.2** |
| Latency p50 / p95 / p99 | 10.52 ms / 12.38 ms / 13.11 ms |
| Heap alloc | 10.16 MB |

## Documentation

- [Architecture](docs/ARCHITECTURE.md): topology, data flow, and engineering decisions
- [API contract](docs/API_CONTRACT.md): REST, public status, subscriber, and probe agent endpoints
- [Contributing](CONTRIBUTING.md)
- [Security policy](SECURITY.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
