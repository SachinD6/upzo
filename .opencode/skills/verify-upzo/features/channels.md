# Notification channels

Notification channels lets an admin add a signed webhook channel, edit it without wiping the stored HMAC secret, confirm the secret stays redacted on read, and delete it.

## Sub-features

- `channels-create` creates an enabled webhook channel with an endpoint URL and HMAC secret.
- `channels-list-proof` confirms the channel appears in the API with redacted secrets.
- `channels-edit-preserves-secret` renames the channel through the drawer while leaving the secret field blank and verifies the stored secret survives.
- `channels-delete` removes the verification channel and restores the seeded channels.

## How to get to it (user POV)

- Open `/channels` from the sidebar, or `/channels?new=1` to open the Add alert channel drawer.
- Choose `Add channel`, pick the `Webhook` provider, fill the name, endpoint URL, and HMAC signing secret, and choose `Create channel`.
- On the channel card choose `Edit`, change fields, and choose `Save channel`.
- On the channel card choose the delete icon and confirm the dialog.

## Driving it with verify-upzo

Preconditions:

- An admin exists, the browser is signed in, and `verify-upzo login` has succeeded.
- The seeded disabled channels `Ops Telegram (Demo)` and `Incident Webhook (Example)` exist. No channel named `Verification Webhook` exists.

- **Create webhook channel.** Open the drawer, choose Webhook, fill the fields, and save. Run `verify-upzo browser open "/channels?new=1"`, `verify-upzo browser click --role button --name "Webhook" --dialog "Add alert channel"`, `verify-upzo browser fill --dialog "Add alert channel" --role textbox --name "Channel name" --value "Verification Webhook"`, `verify-upzo browser fill --dialog "Add alert channel" --role textbox --name "Webhook endpoint URL" --value "https://example.com/upzo-hook"`, `verify-upzo browser fill --dialog "Add alert channel" --role textbox --name "HMAC signing secret" --value "whsec_verification_secret"`, and `verify-upzo browser click --role button --name "Create channel" --dialog "Add alert channel"`. Wait for the card text `Verification Webhook` with `verify-upzo browser wait --text "Verification Webhook"`. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/channels/created.png`.
- **Confirm stored channel is redacted.** Read the channel list from the API. Run `verify-upzo api GET /api/v1/channels --out .opencode/verify-artifacts/upzo/default/channels/list.json`. The `Verification Webhook` object has type `webhook`, `enabled: true`, `config.url` equal to the redacted placeholder `••••••••`, and `config.secret` equal to the redacted placeholder `••••••••`, not the plaintext URL or secret.
- **Edit without wiping the secret.** Open the card's edit drawer, change only the name, leave the secret blank, and save. Run `verify-upzo browser click --role button --name "Edit" --within "Verification Webhook"`, `verify-upzo browser fill --dialog "Edit Verification Webhook" --role textbox --name "Channel name" --value "Verification Webhook Updated"`, and `verify-upzo browser click --role button --name "Save channel" --dialog "Edit Verification Webhook"`. Wait for `Verification Webhook Updated` in the list. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/channels/edited.png`. Read back `verify-upzo api GET /api/v1/channels --out .opencode/verify-artifacts/upzo/default/channels/list-after-edit.json`; `Verification Webhook Updated` still has `config.url` and `config.secret` set to the redacted placeholder `••••••••`, not empty strings.
- **Delete channel.** Choose the card's delete icon and confirm. Run `verify-upzo browser click --role button --name "Delete channel Verification Webhook Updated"` and `verify-upzo browser click --role button --name "Delete channel" --dialog "Delete notification channel"`. The card disappears. Confirm with `verify-upzo api GET /api/v1/channels`; the seeded channels remain and `Verification Webhook Updated` is absent.

## Gotchas

- The drawer title is `Add alert channel` for creation and `Edit Verification Webhook` for the edited name. Pass `--dialog` so role lookups do not hit the page behind the overlay.
- Each channel card has an `Edit` button and a delete icon with the same base names across cards. Scope the edit click with `--within "Verification Webhook"` and use the unique delete aria-label `Delete channel Verification Webhook Updated`.
- `Test alert` would send a real request to the endpoint. The verification recipe uses `https://example.com/upzo-hook` and does not press `Test alert`, so no external notification is sent.
- The secret field shows a saved hint after editing. Leaving it blank preserves the stored secret through the merge. If `list-after-edit.json` shows an empty `config.secret`, the secret-preservation regression is present.
- Creating a channel with an existing name is allowed; slugs are not used. Delete the verification channel after proof so reruns start clean.
