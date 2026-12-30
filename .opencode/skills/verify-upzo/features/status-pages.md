# Status pages

Status pages lets an admin create and delete a public page, and lets visitors load the public page, its JSON payload with ETag reuse, its RSS feed, and an SVG monitor badge.

## Sub-features

- `status-view-seeded` loads the seeded `Upzo Cloud Status` page at `/status/default`.
- `status-create` creates a public page from `/status-pages?new=1` with one attached monitor.
- `status-public` loads the created page at `/status/verification-status`.
- `status-api-etag` returns public JSON with an ETag and answers a matching `If-None-Match` with 304.
- `status-badge` returns an SVG badge with an ETag and 304 reuse.
- `status-rss` returns an RSS feed for the page.
- `status-delete` removes the created page and restores the status page list.

## How to get to it (user POV)

- Open `/status-pages` from the sidebar, or `/status-pages?new=1` to open the Create status page drawer.
- Choose `New status page` or the empty-state create action.
- Open a public page at `/status/{slug}` or through `Open public page` on its admin card.
- Fetch `/api/v1/public/status/{slug}`, `/api/v1/public/status/{slug}/rss.xml`, and `/api/v1/public/badge/{monitor-slug}.svg`.

## Driving it with verify-upzo

Preconditions:

- An admin exists, the browser is signed in, and `verify-upzo login` has succeeded.
- No status page with slug `verification-status` exists. The seeded page `default` exists.

- **View seeded page.** Open `/status/default` and wait for the page heading. Run `verify-upzo browser open /status/default` and `verify-upzo browser wait --role heading --name "Upzo Cloud Status"`. Save `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/status-pages/seeded.aria.txt` and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/status-pages/seeded.png`; the snapshot includes `Core Platform` and `Core API`.
- **Create status page.** Open the drawer, fill the title, attach a monitor, and save. Run `verify-upzo browser open "/status-pages?new=1"`, `verify-upzo browser fill --role textbox --name "Title" --value "Verification Status"`, `verify-upzo browser click --role button --name "Core API"`, and `verify-upzo browser click --role button --name "Create status page"`. Wait for `Verification Status` in the list with `verify-upzo browser wait --text "Verification Status"`. Save `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/status-pages/created-list.png` and `verify-upzo api GET /api/v1/status-pages --out .opencode/verify-artifacts/upzo/default/status-pages/list.json`; the JSON contains slug `verification-status` with one group item.
- **View created public page.** Open `/status/verification-status` and wait for the heading. Run `verify-upzo browser open /status/verification-status`, `verify-upzo browser wait --role heading --name "Verification Status"`, `verify-upzo browser snapshot --path .opencode/verify-artifacts/upzo/default/status-pages/public.aria.txt`, and `verify-upzo browser screenshot --path .opencode/verify-artifacts/upzo/default/status-pages/public.png`. The snapshot includes `Core API` and `Core Services`.
- **Public JSON and ETag.** Fetch the JSON twice. Run `verify-upzo api GET /api/v1/public/status/verification-status --out .opencode/verify-artifacts/upzo/default/status-pages/public.json --headers .opencode/verify-artifacts/upzo/default/status-pages/public.headers`, then run `ETAG=$(grep -i '^etag:' .opencode/verify-artifacts/upzo/default/status-pages/public.headers | tr -d '\r' | cut -d' ' -f2-)` and `verify-upzo api GET /api/v1/public/status/verification-status --header "If-None-Match: $ETAG" --out .opencode/verify-artifacts/upzo/default/status-pages/public-304.body --headers .opencode/verify-artifacts/upzo/default/status-pages/public-304.headers`. The first body has `"title":"Verification Status"`; the second prints `HTTP 304` and its body is empty.
- **SVG badge.** Fetch the seeded monitor badge and reuse its ETag. Run `verify-upzo api GET /api/v1/public/badge/core-api.svg --out .opencode/verify-artifacts/upzo/default/status-pages/badge.svg --headers .opencode/verify-artifacts/upzo/default/status-pages/badge.headers`, then `ETAG=$(grep -i '^etag:' .opencode/verify-artifacts/upzo/default/status-pages/badge.headers | tr -d '\r' | cut -d' ' -f2-)` and `verify-upzo api GET /api/v1/public/badge/core-api.svg --header "If-None-Match: $ETAG" --headers .opencode/verify-artifacts/upzo/default/status-pages/badge-304.headers`. The saved SVG starts with `<svg xmlns` and has `role="img"` with a status label, and the second response prints `HTTP 304`.
- **RSS feed.** Fetch the feed for the seeded page. Run `verify-upzo api GET /api/v1/public/status/default/rss.xml --out .opencode/verify-artifacts/upzo/default/status-pages/rss.xml`. The body starts with `<?xml` or `<rss` and contains `Upzo Cloud Status`.
- **Delete created page.** Return to `/status-pages`, open the delete dialog for the created page, and confirm. Run `verify-upzo browser open /status-pages`, `verify-upzo browser click --role button --name "Delete Verification Status"`, and `verify-upzo browser click --role button --name "Delete status page" --dialog "Delete status page"`. The card disappears. Confirm with `verify-upzo api GET /api/v1/status-pages`; `verification-status` is absent.

## Gotchas

- The status page drawer opens from `/status-pages?new=1`; an existing admin page list is still rendered behind the drawer. Use `--dialog "Create status page"` when clicking a role inside the drawer if a name collides with a card action.
- The monitor pill button is named after the monitor, for example `Core API`. Unselected pills have no check icon; selecting one changes its background.
- The seeded public page `default` is cached with stale-while-revalidate. Use the newly created page for fresh ETag assertions, and use `core-api` for the seeded badge slug.
- `If-None-Match` requires the exact quoted ETag from the previous response. Extract it from the saved header file in the same shell as the follow-up request so `$ETAG` is set; do not hardcode a hash.
- The public page polls every 30 seconds unless locked. Save the snapshot before leaving the page so the artifacts show the loaded state.
- `status-delete` uses the dialog scope because the admin card has its own `Delete` action with a similar accessible name.
