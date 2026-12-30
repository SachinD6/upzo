# Upzo verification map

This directory is the maintained source for verifying the user-facing behavior of Upzo. Read this index first, then follow the matching feature file. The map names user paths, stable handles, commands, and observable proof only.

## Baseline preconditions

- Run commands from the repo root `/home/sxch/upzo`.
- Put the helper on `PATH` in every shell before running recipes: `export PATH="$PWD/.opencode/skills/verify-upzo/bin:$PATH"`. Recipes call the helper as `verify-upzo`.
- Launch an isolated stack with `verify-upzo launch` (default `RUN_ID=default`, API `http://127.0.0.1:18080`, web `http://127.0.0.1:13000`). Use a distinct `RUN_ID`, `UPZO_VERIFY_API_PORT`, and `UPZO_VERIFY_WEB_PORT` for parallel runs, and pass the same `RUN_ID` and overrides to every command in that run. Paths in recipes use `upzo/default/...`; replace `default` with the run ID for a parallel run.
- Run `verify-upzo doctor` and require every check to pass.
- Run `auth.md` `auth-setup` once per fresh run. It creates `admin@upzo.verify` / `upzo-verify-pass-123` through `/setup` and signs the browser in. Then run `verify-upzo login` so API commands use the same admin account.
- The seeded stack includes 6 monitors, 2 disabled channels, 2 incidents, 1 upcoming maintenance window, and public status page `default`. Start each recipe from that baseline unless its preconditions say otherwise.
- Never drive an instance that was not started by this verification run. Do not touch an `upzo` stack on ports `3000`/`8080`.

## Driving conventions

- Treat every command as literal. Keep quoted names and flags unchanged.
- Start each recipe from the baseline state unless its preconditions say otherwise.
- Prefer ARIA roles and accessible names over CSS selectors or DOM position.
- Drive browser actions through `verify-upzo browser ...`.
- Drive authenticated API checks through `verify-upzo api ...`.
- Use `BROWSER=.opencode/skills/verify-upzo/bin/verify-upzo` when a recipe uses `$BROWSER`.
- The browser helper chooses the first matching role/name. When a page repeats the same accessible name per row, drive from the detail page or API by ID instead.
- Restore seeded data after a mutation when the recipe provides a cleanup step. Do not remove proof artifacts during cleanup.

## Proof and skip reporting

- Save artifacts under `.opencode/verify-artifacts/upzo/$RUN_ID/<feature>/`.
- Capture the user action and the resulting state, not only the final screen.
- UI proof includes an ARIA snapshot (`.aria.txt`) and a full-page screenshot (`.png`) with the app identity visible.
- API proof includes the saved response body and saved headers when headers matter, plus the command and exit code.
- Mutation proof includes a read-only second view of stored state: `verify-upzo api GET ...`, a reload, or a public page.
- Record the feature ID and entry point used with every artifact.
- Report an unreachable path with the attempted command and the unmet precondition.
- Do not report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with verify-upzo` starts with `Preconditions:` and pairs each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

## Features

- [Auth and team access](./auth.md) covers first admin setup, sign in, sign out, invalid credentials, and adding a team member.
- [Monitors](./monitors.md) covers monitor creation, immediate checks, pause/edit/resume, bulk import, detail views, and deletion.
- [Status pages](./status-pages.md) covers the seeded public page, admin creation, public rendering, badge SVG, RSS, and ETag reuse.
- [Incidents and maintenance](./incidents-maintenance.md) covers declaring an incident, posting updates, acknowledging, resolving, and scheduling maintenance.
- [Notification channels](./channels.md) covers creating a webhook channel, editing without wiping its secret, and deleting it.
