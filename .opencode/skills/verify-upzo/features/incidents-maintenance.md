# Incidents and maintenance

Incidents and maintenance lets an operator declare an incident, acknowledge it, post a timeline update that resolves it, and schedule and remove a recurring maintenance window.

## Sub-features

- `incident-declare` declares a public incident from the Incidents page.
- `incident-ack` acknowledges the selected incident and shows the acknowledger.
- `incident-update-resolve` posts a resolved update with a message and updates the incident status.
- `incident-api-proof` reads the stored incident back from the API with its status and update.
- `maintenance-create` schedules a daily recurring window and shows the recurrence badge.
- `maintenance-delete` removes the verification window and confirms its absence.

## How to get to it (user POV)

- Open `/incidents` from the sidebar and choose `Declare incident`.
- Select an incident in the queue, choose `Acknowledge`, choose an update status, type in the `Post update` composer, and choose `Post update`.
- Open `/maintenance` from the sidebar and choose `Schedule maintenance`.
- Choose the delete icon on a window card and confirm the dialog.

## Driving it with verify-upzo

Preconditions:

- An admin exists, the browser is signed in, and `verify-upzo login` has succeeded.
- Seeded incidents exist, including the active `Checkout Service Latency Spike (EU)`. No incident titled `Verification incident` exists.
- No maintenance window titled `Verification maintenance` exists.

- **Declare incident.** Open `/incidents`, open the drawer, fill the title and summary, and save. Run `verify-upzo browser open /incidents`, `verify-upzo browser click --role button --name "Declare incident"`, `verify-upzo browser fill --dialog "Declare incident" --role textbox --name "Title" --value "Verification incident"`, `verify-upzo browser fill --dialog "Declare incident" --role textbox --name "Summary" --value "Verification run active incident."`, and `verify-upzo browser click --role button --name "Declare incident" --dialog "Declare incident"`. Wait for the detail heading `Verification incident` with `verify-upzo browser wait --role heading --name "Verification incident"`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/incidents/declared.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/incidents/declared.png`.
- **Acknowledge.** Choose `Acknowledge` on the selected incident. Run `verify-upzo browser click --role button --name "Acknowledge"` and wait for `Ack by` with `verify-upzo browser wait --text "Ack by"`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/incidents/acknowledged.aria.txt`.
- **Post resolved update.** Select `Resolved`, enter a message, and post it. Run `verify-upzo browser click --role radio --name "Resolved"`, `verify-upzo browser fill --placeholder "Share root cause findings, mitigation steps, or recovery status..." --value "Mitigation deployed and verified."`, and `verify-upzo browser click --role button --name "Post update"`. Wait for the timeline message with `verify-upzo browser wait --text "Mitigation deployed and verified."`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/incidents/resolved.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/incidents/resolved.png`.
- **Read incident back.** Fetch the incident list from the API. Run `verify-upzo api GET /api/v1/incidents --out .opencode/verify-artifacts/upzo/default/incidents/incidents.json`. The `Verification incident` object has status `resolved`, `acknowledged_at` set, and an update with message `Mitigation deployed and verified.`.
- **Schedule recurring maintenance.** Open `/maintenance`, open the drawer, fill the title, choose `Daily`, and schedule. Run `verify-upzo browser open /maintenance`, `verify-upzo browser click --role button --name "Schedule maintenance"`, `verify-upzo browser fill --dialog "Schedule maintenance" --role textbox --name "Title" --value "Verification maintenance"`, `verify-upzo browser click --role radio --name "Daily" --dialog "Schedule maintenance"`, and `verify-upzo browser click --role button --name "Schedule window" --dialog "Schedule maintenance"`. Wait for the card text `Verification maintenance` with `verify-upzo browser wait --text "Verification maintenance"`. The card shows `Repeats daily`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/maintenance/created.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/maintenance/created.png`. Read back `verify-upzo api GET /api/v1/maintenance --out .opencode/verify-artifacts/upzo/default/maintenance/windows.json`; the object has `recurrence` set to `daily` and `active` or `upcoming` state.
- **Delete maintenance window.** Choose the window's delete icon and confirm. Run `verify-upzo browser click --role button --name "Delete maintenance window Verification maintenance"` and `verify-upzo browser click --role button --name "Delete window" --dialog "Delete maintenance window"`. The card disappears. Confirm with `verify-upzo api GET /api/v1/maintenance`; the title is absent and the seeded `PostgreSQL 16 Minor Upgrade` remains.

## Gotchas

- The header `Declare incident` button and the drawer footer share the same name. Scope form fills and the submit click with `--dialog "Declare incident"`.
- The `Post update` textarea has no label. Use `--placeholder` with its full placeholder text.
- The status filter tabs also contain the word `Resolved`. Wait for the unique update message after resolving, not the word `Resolved`, then assert the status through the API.
- The maintenance drawer defaults to a one-hour window starting now. On a fresh run those defaults are valid; fill `Starts at` and `Ends at` only when a recipe needs a custom window.
- Deleting maintenance uses the dialog scope because the card delete button's accessible name contains the window title.
- Leave the resolved `Verification incident` in place; there is no delete incident endpoint. Cleanup removes the whole isolated stack after proof.
