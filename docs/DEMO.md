# Browser-only demos

KlubHub Promoter has a demo as well: see [KlubHub Promoter](#klubhub-promoter).

A demo of KlubHub DJ runs at **https://klubhub.io/demo/**. It is the real Nuxt
app built as a static single-page app. An in-browser API replaces the Go
backend, so there is no server, no account, and no network traffic beyond the
static files. Everything a visitor changes is saved in their own browser
(`localStorage`). The **Reset demo** button in the banner restores the sample
data.

All sample data is fictional. The DJ is "Sam Example", the venues are "Club
Alpha" to "Zeta Garden", email addresses use `example.*` domains, and tax IDs
are all zeros.

## How it works

| Piece | Where | What it does |
|---|---|---|
| Build flag | `apps/dj/nuxt.config.ts` | `NUXT_DEMO=1` sets `ssr: false` and `app.baseURL: '/demo/'` (override with `NUXT_APP_BASE_URL`). It adds `<meta name="robots" content="noindex">` and `runtimeConfig.public.demo = true`, and prerenders `/`, `/tracklist`, `/social`, `/epk`, `/gigs`, `/rider`, `/finance`, `/outreach`, and `/releases` as SPA shells (plus `200.html`/`404.html`). It uses an empty `serverDir`, so no Nitro routes, dev mocks or Playwright plugin are bundled, skips the production `NUXT_PUBLIC_API_BASE` guard and the proxy, and builds into `.nuxt-demo`/`.output-demo`. Edition features stay at their defaults (RA import off). |
|| Plugin | `apps/dj/app/plugins/00.demo.client.ts` | Runs first (`enforce: 'pre'`) and does nothing unless `runtimeConfig.public.demo` is set. In the demo it lazy-loads `app/demo` and installs the fetch shim, so normal builds never download the demo code. ||
|| Fetch shim | `libs/ui/app/utils/demoFetch.ts` (shared with the Promoter demo) | Wraps `globalThis.fetch`. Same-origin requests to `<baseURL>api/v1/*` are answered in-process. Everything else (assets, fonts) passes through. The stores' `$fetch` calls go through it unchanged. ||
|| Router and handlers | `apps/dj/app/demo/router.ts`, `handlers/*.ts` | Method + path patterns with one module per domain: settings, tracklists, social, epk, gigs (with venues and contacts), finance, rider, outreach, releases. Status codes and error bodies match the Go API: `{ "error": "..." }` in general, and `{ error, message, problems? }` for finance (see [`INVOICING.md`](./INVOICING.md)) and rider (`{ error, message }`). ||
| Rider rules | `apps/dj/shared/rider-mock/` | The rider contract of `api/internal/rider` as pure code: `updatedAt` tokens on updates (422 missing, 409 stale), name and section limits, unique template names, one rider per live gig, and a deleted template detaching from its riders. The Nitro dev mocks under `apps/dj/server/api/v1/rider/` and the demo both use it. |
| Finance rules | `apps/dj/shared/finance-mock/` | The invoicing contract (tax suggestion, numbering at issue, issue checks, credit notes, corrections, payments, balances) as pure code. The Nitro dev mocks under `apps/dj/server/api/v1/finance/` and the demo both use it, so there is one copy of the rules. |
| Persistence | `apps/dj/app/demo/state.ts` | One JSON document under the `klubhub-demo:v1` key. It is seeded on the first visit. If storage is blocked or full, the demo keeps working in memory. Bump the key's version when the state shape changes incompatibly. |
| Images | `apps/dj/app/utils/apiAssetUrl.ts` | `<img>` tags that point at the API (post images, storage proxy) go through `apiAssetUrl()`. The demo registers a resolver that returns a local data URL. Outside the demo, the path is returned unchanged. |
| Banner | `libs/ui/app/components/Kh/DemoBanner.vue`, used by `apps/dj/app/components/TheDemoBanner.vue` | Reads "DEMO · Your changes stay in this browser" and holds the two-step **Reset demo** button and links to klubhub.io and GitHub. |

## What is simulated

| Area | In the demo |
|---|---|
| Tracklists | Uploads are parsed in the browser. The parser reads rekordbox XML, tab- or comma-separated exports with a header row, and plain `Artist - Title` lines. **Use a sample file** loads a bundled export. Artwork lookups return generated covers, with no calls to Spotify, Discogs or MusicBrainz. Exported images are generated SVG cards, not the Playwright PNG render. |
| Social | A fictional Instagram account, `@sam.example`, is connected. Scheduled posts become "published" once their time passes, and **Retry** publishes a failed post at once. Nothing is sent to Instagram. |
| EPK | Content autosaves. Photos are stored as data URLs, capped at 750 KB each and about 3 MB in total. PDF export produces a simple text PDF made in the browser. The full app renders a designed PDF on the server. |
| Gigs | Full CRUD, links to venues, contacts and tracklists, and filters. The booking PDF is a generated text PDF. **Export iCal** downloads an `.ics` file, because a live feed URL needs a server. |
|| Finance | Every invoicing rule from the shared core applies: drafts from gigs, EU reverse charge, US invoices with withholding, issuing, payments, credit notes and corrections. The "Earnings" panel is fully wired: the income/expense ledger, multi-currency summaries (FIN-06 / FIN-09), per-gig / per-month / per-year P&L (FIN-07), gig-linked auto-income on `payment_status → paid` (FIN-03) and persistent FIN-04 / FIN-05 reconciliation prompts work from the same shared rules as the production app. No tax/VAT amounts are shown (FIN-10). ||
|| Outreach | Availability slots with city/country/genres/fee, matching promoter contacts and venues per city, reusable booking-request templates, sending a request (recorded in the sent log with EPK attachment — no email is sent), and a do-not-contact list. ||
|| Releases | Three sample releases (one overdue) with deadlines, shown in the list and the timeline strip. Create, edit and delete releases, move their status, and manage deadlines, platform links and the promo checklist. The API's validation applies. ||
|| Not included | Resident Advisor import (open source, but the demo has no RA endpoints), email sending, and multi-user access. ||

## Build and preview locally

```sh
# Build into dist/demo (base URL /demo/)
pnpm nx run @dev/dj:build-demo

# Serve it under /demo/ like GitHub Pages does
mkdir -p /tmp/klubhub-pages && rm -rf /tmp/klubhub-pages/demo && cp -R dist/demo /tmp/klubhub-pages/demo
python3 -m http.server 8090 --directory /tmp/klubhub-pages --bind 127.0.0.1
# open http://127.0.0.1:8090/demo/
```

To serve from a server root instead, build with
`NUXT_APP_BASE_URL=/ pnpm nx run @dev/dj:build-demo` and serve `dist/demo`
directly. `DEMO_OUT_DIR` changes the output folder.

A normal dev server (`pnpm nx serve @dev/dj`) and production builds are
unaffected: without `NUXT_DEMO` the plugin is a no-op and the demo code is
never loaded.

## Tests

```sh
pnpm nx test @dev/dj                      # includes tests/demo-*.test.ts and tests/finance-mocks.test.ts
pnpm exec playwright install chromium     # once
pnpm nx run @dev/dj:test-demo             # browser smoke test (apps/dj/tests-demo/smoke.test.mjs)
```

The smoke test serves `dist/demo` under `/demo/` from a local static server
and visits every page. It fails on any console error or on any request that
leaves the local server. It also creates a draft invoice from a played gig and
checks that **Reset demo** restores the seed data. It builds the demo first if
`dist/demo` is missing (`DEMO_REBUILD=1` forces a rebuild).

## Publishing

`.github/workflows/pages.yml` has a `demo` job. It installs the pnpm
workspace, runs the demo unit tests, and builds both demos. The site job then
copies the result to `dist/site/demo/` before uploading the Pages artifact.
The workflow runs on changes to `apps/dj/**` and `apps/promoter/**` so the demos
track the apps. See
[`github-pages.md`](./github-pages.md).

GitHub Pages serves only the site's root `404.html`, so an unknown path under
`/demo/` does not fall back to the app. The seven app pages each have their own
`index.html`, so direct links to them work.

## Updating the seed data

The seed lives in `apps/dj/app/demo/seed/`: `tracklists.ts`, `gigs.ts` and
`content.ts` (settings, EPK, social). Finance gigs, customers and invoices
come from `apps/dj/shared/finance-mock/seed.ts`. Dates are offsets from the
visitor's "today", so upcoming gigs stay upcoming.

Rules for seed data:

- Keep it obviously fictional. Do not use real people, venues, festivals,
  clubs, labels, companies, brands or street addresses. Use `example.com` or
  `example.test` style domains and zero-padded IDs. A unit test checks that
  every email address uses an example domain.
- Returning visitors keep their stored copy. If they must see new seed data,
  bump `STORAGE_KEY` in `state.ts` (for example to `klubhub-demo:v2`).
- Run `pnpm nx test @dev/dj` and the smoke test afterwards.

When the app calls a new endpoint, add a handler to the matching module in
`apps/dj/app/demo/handlers/`. Unknown `/api/v1` routes answer 404 in the demo.

## KlubHub Promoter

The Promoter demo runs at **https://klubhub.io/demo/promoter/**. It is built the
same way (`NUXT_DEMO=1`, static, no server), with one difference: it has no
demo handlers of its own. It runs the dev mock handlers under
`apps/promoter/server/api/v1/` in the browser, so the demo and `nuxt dev`
always behave the same. When the app calls a new endpoint, add the mock route
and the demo has it too.

| Piece | Where | What it does |
|---|---|---|
| Build flag | `apps/promoter/nuxt.config.ts` | As in the DJ app. `nuxt-security` and `nuxt-nats` are left out, because there is no server. Normal builds drop the demo plugin at build time, and with it the demo code and the mocks. |
| Mocks in the browser | `apps/promoter/demo-vite-plugin.mjs`, `app/demo/h3.ts`, `app/demo/node.ts` | Gives the mock files browser versions of the h3 helpers, `Buffer` and `node:crypto` they use. A mock that needs another helper has to add it there. |
| Routing and saved state | `apps/promoter/app/demo/backend.ts` | Routes by file name, like Nitro. After every change it saves `mockState` (exported by `-mockDb.ts`) and the sealed key data under the `klubhub-promoter-demo:v1` key. New mock data that must survive a reload goes into `mockState`. Bump the key when a shape changes incompatibly. |
| Direct links | `apps/site/public/404.html` | GitHub Pages has no file for a single event or venue. The site's 404 page opens the demo, which restores the address. |

Visitors start signed in as an owner with two-factor on. After LOGOUT, any email
and password signs in. No email is sent: a booking offer only appears in the sent
log. Uploaded files are read in the browser.

Not included: the door app (`/door`) and setting up door phones. They need a
camera, a service worker, a second device and a server, so the demo shows a
short explanation there (`app/demo/DoorPage.vue`).

The mock data must follow the rules in
[Updating the seed data](#updating-the-seed-data). A unit test checks its domains.

```sh
pnpm nx run @dev/dj:build-demo            # first: it replaces dist/demo
pnpm nx run @dev/promoter:build-demo      # into dist/demo/promoter
pnpm --filter @dev/promoter exec vitest run app/demo
```
