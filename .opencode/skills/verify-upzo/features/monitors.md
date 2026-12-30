# Monitors

Monitors lets an operator create a check, open its detail page, run an immediate check, pause it, edit it without losing the paused state, import monitors in bulk, and delete it.

## Sub-features

- `monitors-create` creates an HTTP monitor from the New monitor drawer.
- `monitors-detail` opens the monitor detail page and shows status, regions, and check history.
- `monitors-check` runs an immediate check and records a result.
- `monitors-pause-edit` pauses a monitor, saves an edit while paused, and confirms it stays paused.
- `monitors-import` bulk imports JSON monitors including heartbeat grace and ping types.
- `monitors-delete` deletes the verification monitor and removes it from the list.

## How to get to it (user POV)

- Open `/monitors` from the sidebar or `/monitors?new=1` to open the New monitor drawer directly.
- Choose `New monitor` in the page header or the empty state.
- Choose a monitor name in the list to open `/monitors/{id}`.
- On the detail page choose `Run check`, `Pause` or `Resume`, `Edit`, or the delete icon.
- Choose `Import JSON` on `/monitors`, or call `POST /api/v1/monitors/import` with an API key or session.

## Driving it with verify-upzo

Preconditions:

- An admin exists, the browser is signed in, and `verify-upzo login` has succeeded.
- No monitor named `Verification API` or slug `verification-heartbeat` exists. The seeded monitors exist.

- **Create HTTP monitor.** Open `/monitors?new=1`, fill the required fields, and save. Run `verify-upzo browser open "/monitors?new=1"`, `verify-upzo browser fill --role textbox --name "Name" --exact --value "Verification API"`, `verify-upzo browser fill --role textbox --name "Target URL" --value "http://127.0.0.1:8080/healthz"`, and `verify-upzo browser click --role button --name "Create monitor"`. Wait for the link `Verification API` in the list with `verify-upzo browser wait --role link --name "Verification API"`. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/monitors/monitors-create.png` and `verify-upzo api GET /api/v1/monitors --out .opencode/verify-artifacts/upzo/default/monitors/list.json`; the JSON includes slug `verification-api` and target `http://127.0.0.1:8080/healthz`.
- **Open detail and run check.** Choose the `Verification API` link, then choose `Run check`. Run `verify-upzo browser click --role link --name "Verification API"`, `verify-upzo browser wait --role heading --name "Verification API"`, and `verify-upzo browser click --role button --name "Run check"`. Wait for an `OK · 200` result row with `verify-upzo browser wait --text "OK · 200"`, then save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/monitors/monitors-detail.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/monitors/monitors-detail.png`. A `200` check result for `127.0.0.1:8080/healthz` proves the probe ran.
- **Pause, edit, and confirm paused state.** From the detail page, choose `Pause`, then choose `Edit`, then save without changes. Run `verify-upzo browser click --role button --name "Pause"`, `verify-upzo browser wait --role button --name "Resume"`, `verify-upzo browser click --role button --name "Edit"`, and `verify-upzo browser click --role button --name "Save changes"`. The drawer closes and the page still shows a `Resume` button, not `Pause`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/monitors/monitors-paused-edit.aria.txt`. Choose `Resume` to restore an active monitor; wait for the `Pause` button.
- **Bulk import.** Import one heartbeat monitor and one ping monitor. Run `verify-upzo api POST /api/v1/monitors/import --data '{"monitors":[{"name":"Verification Heartbeat","slug":"verification-heartbeat","type":"heartbeat","target":"verification-heartbeat","interval_seconds":60,"heartbeat_grace_seconds":120},{"name":"Verification Ping","slug":"verification-ping","type":"ping","target":"127.0.0.1","interval_seconds":60}]}' --out .opencode/verify-artifacts/upzo/default/monitors/import.json`. The response has 2 entries under `created` and an empty `errors` array. Read back `verify-upzo api GET /api/v1/monitors --out .opencode/verify-artifacts/upzo/default/monitors/list-after-import.json`; `verification-heartbeat` has `heartbeat_grace_seconds: 120` and `verification-ping` has type `ping`.
- **Delete verification monitor.** Return to `/monitors`, open the created monitor, choose the delete icon, and confirm. Run `verify-upzo browser open /monitors`, `verify-upzo browser click --role link --name "Verification API"`, `verify-upzo browser click --role button --name "Delete monitor"`, and `verify-upzo browser click --role button --name "Delete monitor" --dialog "Delete monitor"`. The browser returns to `/monitors` and the link `Verification API` is gone. Confirm with `verify-upzo api GET /api/v1/monitors`; `verification-api` is absent.
- **Cleanup imported monitors.** Read `list-after-import.json` for the two IDs, then run `verify-upzo api DELETE /api/v1/monitors/<heartbeat-id>` and `verify-upzo api DELETE /api/v1/monitors/<ping-id>`. Both return `HTTP 204`.

## Gotchas

- The table repeats `Pause monitor`, `Run check now`, and `Delete monitor` on every row. `verify-upzo browser click` picks the first match, so drive pause, edit, check, and delete from the monitor detail page.
- The monitor list search box's accessible name starts with `Search name, target, type, tag...`, so `--name "Name"` without `--exact` fills the search box instead of the drawer's Name field. Keep `--exact` on the Name fill.
- `Run check` is disabled for heartbeat monitors. Use the HTTP monitor for the immediate check recipe.
- The seeded `Core API` monitor points at `https://api.upzo.dev/healthz`, which is demo data. Use `http://127.0.0.1:8080/healthz` for a deterministic local check because the `upzo` container serves its own health endpoint.
- Importing an existing slug is skipped and reported in `errors`. If the import response is not 2 created and 0 errors, the baseline is dirty; restart with a fresh `RUN_ID`.
- A monitor edit must preserve `paused`. If saving the edit resumes the monitor, `monitors-pause-edit` fails even if the drawer closed.
- Delete the verification monitors after proof. The stack is disposable, but a leftover `verification-api` monitor breaks a rerun of the create recipe.
