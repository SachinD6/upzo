---
name: verify-upzo
description: Verify Upzo against an isolated Docker Compose stack with real browser and API evidence. Use for changes to the Go API/engine, Next.js dashboard, public status pages, auth, monitors, incidents, maintenance, channels, or alerts.
---

# Verify Upzo

Upzo is a self-hosted uptime monitor. The primary surface is the Next.js dashboard and public status pages at `http://127.0.0.1:$WEB_PORT`, backed by the Go API at `http://127.0.0.1:$API_PORT` and PostgreSQL/TimescaleDB. The repo has no browser test suite, so drive a disposable stack with the helpers below.

## Launch

Run from the repo root. `RUN_ID` defaults to `default`; use a distinct `RUN_ID` for a parallel run.

```bash
cd /home/sxch/upzo
.opencode/skills/verify-upzo/bin/verify-upzo launch
```

`launch` runs `docker compose -p upzo-verify-$RUN_ID -f docker-compose.yml up --build -d --wait` with `SEED_DEMO=true`, `TELEGRAM_POLL_ENABLED=false`, `POSTGRES_USER=upzo`, `POSTGRES_PASSWORD=upzo`, and `POSTGRES_DB=upzo`. It uses host ports `18080` (API) and `13000` (web) by default, isolated volumes, and refuses to start if the state file exists, the compose project exists, or either port is taken. Existing `upzo` compose projects on `3000`/`8080` are never touched.

Seed data on first boot: 6 monitors (`Core API`, `Web Dashboard`, `Checkout Service`, `Auth TLS Certificate`, `Primary DNS`, `Nightly Backup Cron`), 2 disabled channels, 1 active incident, 1 resolved incident, 1 upcoming maintenance window, and public status page `default` titled `Upzo Cloud Status`. No user is seeded, so `/setup` creates the first admin.

Ready means all three containers are healthy, `/readyz` returns 200, the seeded status page loads, `/login` returns 200, and the web server proxies `/api/v1/auth/setup` to the API. `launch` waits for all of these and writes state to `/tmp/upzo-verify-$RUN_ID/state.env`.

For a parallel instance, set distinct values on every command:

```bash
RUN_ID=run2 UPZO_VERIFY_API_PORT=28080 UPZO_VERIFY_WEB_PORT=23000 .opencode/skills/verify-upzo/bin/verify-upzo launch
```

Teardown: `.opencode/skills/verify-upzo/bin/verify-upzo stop` with the same `RUN_ID`. Never run bare `docker compose down`, because the user's own `upzo` stack may be running.

## Doctor

Run this first whenever a command fails or an instance looks stale. It is read-only.

```bash
.opencode/skills/verify-upzo/bin/verify-upzo doctor
```

It checks that the `postgres`, `upzo`, and `web` containers are running and healthy, the published ports match the state file, the git HEAD and source tree hash match the launch build, every SQL file in `migrations/` is applied in `schema_migrations`, `/healthz` reports `role=all` and `queue=postgres`, `/readyz` returns 200, the seeded status page loads, `/login` returns 200, and the web API proxy responds. Fix or relaunch when any line fails.

## Drive

One helper CLI drives both the API and a persistent headless Chrome session. Cookies and localStorage persist between browser commands because Chrome stays alive under `/tmp/upzo-verify-$RUN_ID/`. Chrome tabs are not visible; use snapshots and screenshots for evidence.

API commands use an isolated cookie jar:

```bash
# After features/auth.md auth-setup creates the default admin:
.opencode/skills/verify-upzo/bin/verify-upzo login
.opencode/skills/verify-upzo/bin/verify-upzo api GET /api/v1/monitors \
  --out .opencode/verify-artifacts/upzo/default/monitors/list.json
```

`login` defaults to `admin@upzo.verify` / `upzo-verify-pass-123`. `api` prints the body to stdout and `HTTP <code>` to stderr, exits 1 on non-2xx, and accepts `--data`, `--out`, `--headers`, and repeatable `--header 'Name: Value'`. Paths are relative to the repo root for `--out` and `--headers`.

Browser commands:

```bash
BROWSER=.opencode/skills/verify-upzo/bin/verify-upzo
$BROWSER browser open "/monitors?new=1"
$BROWSER browser fill --role textbox --name "Name" --value "Verification API"
$BROWSER browser fill --role textbox --name "Target URL" --value "http://127.0.0.1:8080/healthz"
$BROWSER browser click --role button --name "Create monitor"
$BROWSER browser wait --role link --name "Verification API"
$BROWSER browser snapshot --path .opencode/verify-artifacts/upzo/default/monitors/list.aria.txt
$BROWSER browser screenshot --path .opencode/verify-artifacts/upzo/default/monitors/list.png
```

Available browser subcommands: `open /path`, `click`, `fill`, `select`, `press --key`, `wait`, `snapshot`, `screenshot`, `url`, `close`. `click`, `fill`, `select`, and `wait` use Playwright `getByRole`, prefer stable roles and accessible names, match names by substring unless `--exact` is passed, and choose the first match. Add `--dialog <title>` to scope a lookup to a modal or drawer, or `--within <text>` to scope to an `<article>` card containing that text. `fill` also accepts `--placeholder <text>` for unlabeled textareas and inputs. `wait` also accepts `--text` or `--url`. Relative snapshot and screenshot paths resolve from the repo root.

The browser driver resolves Playwright from the repo, `UPZO_PLAYWRIGHT_MODULE`, or `~/.npm/_npx/*/node_modules/playwright`, and resolves Chrome from `UPZO_CHROME_EXECUTABLE`, Playwright's bundled browser, system Chrome, or `~/.cache/ms-playwright`. If either is missing, install them in the environment or set the override variables.

## Evidence

Save proof under `.opencode/verify-artifacts/upzo/$RUN_ID/<feature>/`. The path is printed by `verify-upzo artifacts`.

Proof standards:

- Exercise the real user path through the UI or public API. Do not use test-only endpoints or internal setters.
- Capture the action and the resulting state, not only the final screen. A snapshot or screenshot after navigation is not proof the mutation succeeded.
- Verify side effects through a second read: `verify-upzo api GET ...`, a reload, a public page, or an HTTP header dump.
- UI proof includes an ARIA snapshot ending in `.aria.txt` and a full-page PNG screenshot with the page identity visible.
- API proof includes the saved response body and, where headers matter, `--headers` output. Include the command and exit code for failed attempts.
- Record the feature ID and entry point in the artifact filename or path, for example `monitors/monitors-create.png`.
- Mocks are allowed only at a boundary that already isolates an external system, such as a local webhook receiver. Do not substitute a mock for the Upzo UI or API when the feature is in the product.
- If a journey needs a missing precondition, report the failure and record the reason in that feature's Gotchas. Do not weaken the journey to make it pass.
- Proof artifacts survive `stop`. Never delete `.opencode/verify-artifacts/`.

## Cleanup

```bash
.opencode/skills/verify-upzo/bin/verify-upzo stop
```

`stop` closes only the Chrome process it started, runs `docker compose -p upzo-verify-$RUN_ID down -v --remove-orphans`, and removes `/tmp/upzo-verify-$RUN_ID`. It never kills by process name and never touches other compose projects. After teardown, confirm the proof files still exist under `.opencode/verify-artifacts/upzo/$RUN_ID/`.

## Helpers

| Path | Purpose |
| --- | --- |
| `.opencode/skills/verify-upzo/bin/verify-upzo` | Executable CLI: `launch`, `doctor`, `login`, `api`, `browser`, `artifacts`, `stop`. |
| `.opencode/skills/verify-upzo/bin/upzo-browser.mjs` | Persistent Chrome driver used by `verify-upzo browser`. |
| `.opencode/skills/verify-upzo/features/README.md` | Feature map index and baseline conventions. |
| `.opencode/skills/verify-upzo/features/auth.md` | First admin setup, sign in, sign out, team member creation. |
| `.opencode/skills/verify-upzo/features/monitors.md` | Create, check, pause/edit/resume, import, and delete monitors. |
| `.opencode/skills/verify-upzo/features/status-pages.md` | Public status page, badge, RSS, ETag, and admin creation. |
| `.opencode/skills/verify-upzo/features/incidents-maintenance.md` | Incident lifecycle and maintenance windows. |
| `.opencode/skills/verify-upzo/features/channels.md` | Channel creation, secret preservation on edit, and deletion. |

Keep the map current as the app changes with `@maintain-verification-skill`.
