# Auth and team access

Auth and team access lets a fresh Upzo instance create its first administrator, sign in and out, reject bad credentials, and let an admin add a workspace member with a role.

## Sub-features

- `auth-setup` creates the first admin from `/setup` and lands on the dashboard.
- `auth-invalid` rejects a wrong password on `/login` with a visible alert.
- `auth-sign-in` signs in an existing admin and restores the dashboard.
- `auth-sign-out` clears the session from the sidebar and returns to `/login`.
- `auth-member` adds a viewer account in Settings -> Team and shows it in the team list and API.

## How to get to it (user POV)

- Open `/setup` on a fresh instance with no users.
- Open `/login` from the sign-in page or after signing out.
- Choose the `Sign out` icon button in the sidebar footer.
- Open Settings, choose the `Team` tab, and choose `Add team member`.

## Driving it with verify-upzo

Preconditions:

- A fresh isolated stack is running and `verify-upzo doctor` passes.
- `/api/v1/auth/setup` reports `needs_setup: true`. If an admin already exists, skip `auth-setup` and start at `auth-invalid`.

- **Setup admin.** Open `/setup` and fill the form. Run `verify-upzo browser open /setup`, then `verify-upzo browser fill --role textbox --name "Name" --value "Upzo Verify Admin"`, `verify-upzo browser fill --role textbox --name "Email" --value "admin@upzo.verify"`, `verify-upzo browser fill --role textbox --name "Password" --value "upzo-verify-pass-123"`, and `verify-upzo browser click --role button --name "Create workspace"`. Wait for the dashboard with `verify-upzo browser wait --role heading --name "Overview"`. The sidebar shows `Upzo Verify Admin` and `admin@upzo.verify`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/auth/setup-dashboard.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/auth/setup-dashboard.png`.
- **Confirm admin session.** Log the API client in and read the current user. Run `verify-upzo login`, then `verify-upzo api GET /api/v1/auth/me --out .opencode/verify-artifacts/upzo/default/auth/me.json`. The body contains `admin@upzo.verify` and `"role":"admin"`.
- **Sign out.** Open `/`, choose `Sign out`, and wait for the login heading. Run `verify-upzo browser open /`, `verify-upzo browser click --role button --name "Sign out"`, and `verify-upzo browser wait --role heading --name "Sign in to Upzo"`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/auth/signed-out.aria.txt`.
- **Invalid sign in.** Enter a wrong password. Run `verify-upzo browser fill --role textbox --name "Email" --value "admin@upzo.verify"`, `verify-upzo browser fill --role textbox --name "Password" --value "wrong-password"`, and `verify-upzo browser click --role button --name "Continue"`. A `role=alert` with `Invalid email or password.` appears and the URL stays `/login`. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/auth/invalid-login.png`.
- **Sign in.** Replace the password with the real one. Run `verify-upzo browser fill --role textbox --name "Password" --value "upzo-verify-pass-123"` and `verify-upzo browser click --role button --name "Continue"`. Wait for `Overview` and save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/auth/signed-in.aria.txt`.
- **Add viewer.** Open `/settings`, choose the `Team` tab, and add a viewer. Run `verify-upzo browser open /settings`, `verify-upzo browser click --role tab --name "Team"`, `verify-upzo browser click --role button --name "Add team member"`, `verify-upzo browser fill --role textbox --name "Display name" --value "Viewer Verify"`, `verify-upzo browser fill --role textbox --name "Email address" --value "viewer@upzo.verify"`, `verify-upzo browser fill --role textbox --name "Temporary password" --value "viewer-pass-123"`, `verify-upzo browser click --role radio --name "Viewer"`, and `verify-upzo browser click --role button --name "Add member"`. Wait for `viewer@upzo.verify` in the team list. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/auth/team-viewer.png` and `verify-upzo api GET /api/v1/users --out .opencode/verify-artifacts/upzo/default/auth/users.json`; the JSON includes `viewer@upzo.verify` with role `viewer`.
- **Restore baseline.** Remove the viewer. Run `verify-upzo browser click --role button --name "Remove viewer@upzo.verify"`, then `verify-upzo browser click --role button --name "Remove user"`. The `viewer@upzo.verify` row disappears. Confirm with `verify-upzo api GET /api/v1/users`.

## Gotchas

- `auth-setup` only succeeds while the database has no users. Running it after setup shows `Instance already configured`.
- `verify-upzo login` fails with `login failed` until `auth-setup` has created the admin, because `/setup` is the only way to create the first account.
- `Sign out` is in the desktop sidebar footer. Keep the helper viewport at its default 1440x1000 so the sidebar is visible.
- The setup form hints are part of the wrapping label text. `--name "Email"` and `--name "Password"` match by substring; do not pass `--exact`.
- The Add team member modal resets when closed. Fill all fields before choosing `Add member`.
