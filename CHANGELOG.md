# Changelog

All notable changes to KlubHub DJ are documented in this file. The
format follows [Keep a Changelog](https://keepachangelog.com/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Fixed

- Outreach: the page opens on a new install. Until now it crashed while there
  were no open dates, sent requests or do-not-contact entries.

## [1.6.1] - 2027-01-01

### Upgrade notes

- Upgrade from `v1.4.0` or later. Migrations 050–051 run on start; Promoter has
  none.
- Update to `v1.6.0` first if you want to be able to roll back.
  `./klubhub rollback` to `v1.6.0` works with the migrated database. On an older
  version, saving the press kit and connecting Instagram fail.
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.6.1`.

### Changed

- Groundwork for several DJs per install: the press kit, the Instagram account
  and scheduled posts belong to a tenant. Nothing changes in use.

### Fixed

- Earnings: receipts can be added to an entry. Until now every upload was
  refused.
- Outreach: booking requests go out when BOOKING CONTACT on the EPK page has an
  email address in it. Until now they were always refused. The signature uses
  the DJ name from the same page.
- Tracklists: the list shows how many tracks each one has, not always 0.
- EPK: deleting a photo only works for a photo of the press kit. Before, any
  stored file could be deleted by its path.
- Installs that follow `main` get server-only changes too: they now build a new
  KlubHub DJ image.

## [1.6.0] - 2026-12-30

### Upgrade notes

- Upgrade from `v1.4.0` or later. Migrations 047–049 run on start; Promoter has
  none. `./klubhub rollback` to `v1.5.2` or `v1.5.1` works with the migrated
  database, but `v1.5.1` lacks the security fixes.
- Coming from `v1.5.1` or older, also do the two things by hand from the
  [v1.5.2 release notes](docs/release-notes/v1.5.2.md#what-you-need-to-do).
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.6.0`.

### Added

- Releases: EDIT and DELETE on a release's page. The form for a new release now
  has every field as well: label, distributor, format and notes. The page shows
  those details.
- Demo: a release's page works, with status, deadlines, links and checklist.
  Until now it only showed RETRY.
- Demo: KlubHub Promoter has a browser demo too, at
  https://klubhub.io/demo/promoter/. The door app is not part of it.

### Changed

- Groundwork for several DJs per install: tracklists, riders and settings now
  belong to a tenant. Nothing changes in use.
- The sample data of the Promoter dev server uses invented names only.
- klubhub.io lists the KlubHub Promoter features one by one, like KlubHub DJ.

## [1.5.2] - 2026-12-30

### Upgrade notes

- Security fixes only. There are no migrations, and `./klubhub rollback` goes
  back to `v1.5.1`.
- Two things the update cannot do for you: protect older archives of
  `scripts/backup.sh`, and add a login to a proxy that has none
  ([release notes](docs/release-notes/v1.5.2.md#what-you-need-to-do)).
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.5.2`.

### Changed

- Promoter: the audience list loads 500 contacts at a time, with LOAD MORE.

### Security

- Social links in the press kit must be web links. A link that runs a script is
  refused, and one saved earlier no longer runs.
- Cover art is downloaded from public internet addresses only, never from the
  server's own network.
- Only a failed social post can be retried. Retrying a published one would have
  posted it again.
- Promoter: the audience list no longer carries each contact's consent IP
  address and form text.
- `scripts/backup.sh` writes archives only their owner can read. **Older
  archives stay as they are:** run `chmod 600` on them once.
- The nginx example in `docs/PRODUCTION.md` had no login. **If you copied it,
  add one:** KlubHub DJ has none of its own, so anyone could open your install.

## [1.5.1] - 2026-12-30

### Upgrade notes

- Only the setup scripts change. There are no migrations, and
  `./klubhub rollback` to `v1.5.0` works where `v1.5.0` could start.
- If your install on Linux never started, run the install command again with the
  same folder ([release notes](docs/release-notes/v1.5.1.md#if-your-install-never-started)).
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.5.1`.

### Fixed

- On Linux, KlubHub DJ and Promoter start when they are installed as root or as
  any user other than uid 1000. Until now their containers could not read their
  own secrets.

## [1.5.0] - 2026-12-30

### Upgrade notes

- Upgrade from `v1.4.0`. Migrations 042–046 run on start (Promoter runs
  00021–00023); after them,
  `./klubhub rollback` to `v1.4.0` works, but going back to `v1.3.1` or older
  breaks the gig list and adding do-not-contact entries.
- `./klubhub update` on `v1.3.1` or older can't reach a newer version, because
  images moved to `ghcr.io/eun-records`. Go to `v1.4.0` with its own installer
  first ([release notes](docs/release-notes/v1.5.0.md#upgrading)).
- On the first start, hidden metadata is removed from the photos and post
  images already in storage. This runs once, in the background.
- Existing calendar links keep working until you make a new one under
  Gigs → CALENDAR LINK → NEW LINK.
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.5.0`.

### Added

- Gigs: CALENDAR LINK copies a full or a busy-only calendar link. NEW LINK
  replaces both, and older links stop working.
- Promoter door: ADD A DOOR PHONE shows a QR code that sets up a phone without
  signing in on it. The code works once, for 10 minutes. The door app has a
  proper icon and shows how to add it to the home screen
  ([guide](docs/DOOR.md)).
- Promoter door: works with gloves and cold hands. Bigger buttons and text, a
  shaky double tap counts once, UNDO no longer moves the buttons, the INSIDE
  count stays in view while scrolling, and the screen stays on where the phone
  allows it.
- Promoter: EMERGENCY ERASE on every event lets an owner erase its guest data at
  any time, even during the night. It also revokes every door phone and signs
  everyone out ([guide](docs/DOOR.md#emergency-erase)).
- Installer: `./klubhub set promoter PROMOTER_BACKUP_GUESTS=false` keeps guest
  lists, tickets and check-ins out of backups, so an erased name can't come
  back from one. Restoring such a backup loses those lists
  ([guide](docs/OPERATIONS.md#keep-guest-names-out-of-backups)).

### Changed

- Contacts, venues, invoices, payments, finance entries, the billing profile,
  stored documents, sent emails, agreements and outreach now belong to a
  tenant as well ([ADR 0008](docs/adr/0008-dj-tenant-isolation.md)). Each
  tenant has its own series of invoice numbers and its own daily outreach
  limit. An existing install's data goes to its only tenant; nothing changes
  in use.
- CI runs the KlubHub DJ browser tests. They build the app once instead of
  three times at the same moment, which is what made them fail at random.

### Fixed

- SECURITY.md said that deleting an organisation also makes its older backups
  unreadable. It doesn't: they hold the key.
- Installer: on x86 machines, DJ `v1.3.1` and later now run natively as
  `linux/amd64` instead of through arm64 emulation. Older arm64-only tags
  still use emulation (`--emulate-arm64`).
- E-invoices work on ARM servers. The Compose files forced the x86 build of the
  e-invoice service, which can't start there without emulation.
- Tracklists: finding a cover no longer crashes the app when a Spotify or
  Discogs key is set.
- Tracklists: uploaded covers no longer disappear after 7 days. Covers that
  already did come back.
- Installer: `./klubhub backup` fails when the file storage could not be
  copied, instead of reporting a complete backup.
- Social: DISCONNECT asks first and says how many scheduled posts would become
  drafts. The queue then shows them as drafts without a reload.
- Gigs: AVG FEE and YTD EARNED show one amount per currency instead of adding
  different currencies together as euros.
- Gigs: closing a gig form with unsaved changes asks before discarding them.
  Escape in the venue or contact list closes only that list.
- Riders: past gigs are listed even when there are upcoming ones, failed loads
  are reported, and RETRY works.
- Press photos, stage plots and post images are stored without location, camera
  and other hidden metadata. The image itself is not re-compressed.
- Gigs: the calendar button copied a link that did not work.
- Promoter door: a revoked phone erases its guest list, key and unsent actions
  the next time it is online with the door page open.

## [1.4.0] - 2026-12-22

### Upgrade notes

- Migrations 036–039 (releases, deadlines, platform links, promo checklist)
  and 041 (gigs belong to a tenant) run automatically on start. There is no
  040. Promoter runs 00018–00020 (marketing, campaigns, campaign clicks).
- The app now runs its queries as the `klubhub_dj_app` role, which it creates
  on start. The database user must be allowed to create roles. The user that
  `docker-compose.prod.yml` and the installer create already can.
- Images moved to `ghcr.io/eun-records`. `docker-compose.prod.yml` and the
  installer use it; if you set `IMAGE_REPOSITORY` to `ghcr.io/lithqube/...`,
  change it. Tags up to `v1.3.1` stay at `ghcr.io/lithqube`.
- Promoter campaign sends answer `422 marketing_not_permitted` until you set
  `MARKETING_PROVIDER_PERMITS_MARKETING=true`. Set it only if your email
  provider's terms allow marketing mail.
- `./klubhub rollback` to `v1.3.1` keeps working with the migrated database.
- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.4.0`.

### Added

- **Release Planner (Phase 6).** Plan releases with a status workflow,
  deadlines that flag when overdue, links to each platform, and a promo
  checklist that starts from a default template. A releases page lists them
  with a timeline, and each release has a detail page.
- **Promoter campaign email (preview, API only).** The Promoter API sends
  campaigns only to contacts who consented, through SMTP or Plunk, from a send
  queue. The Campaigns page does not use it yet. Mails carry
  one-click unsubscribe headers (RFC 8058), bounces and complaints suppress the
  address, link clicks are counted, and a checker reports the sending domain's
  SPF, DKIM and DMARC.
- Installer: `--name` runs several installs on one machine, each with its own
  Compose projects. Without it nothing changes.

### Changed

- Groundwork for one DJ app serving several DJs
  ([ADR 0008](docs/adr/0008-dj-tenant-isolation.md)). Gigs and their links now
  belong to a tenant, and the database hides other tenants' rows. An existing
  install gets one tenant that owns all its gigs; nothing changes in use.
- The repository moved to `EUN-Records/klubhub`, and images publish to
  `ghcr.io/eun-records`.

### Fixed

- Installer: `./klubhub backup` and the automatic backup before
  `./klubhub update` dumped a running Promoter database only when the
  Promoter image tag happened to be set. Otherwise Compose failed, the
  database looked stopped, and its files were copied while it was running,
  which may not restore. The backup now uses the saved tag and origin.
- Promoter door scanner: when the camera failed late, it moved the focus away
  from the control door staff were using.

### Security

- Go 1.26.12 and `golang.org/x/net` v0.64.0 clear new govulncheck findings in
  `net/http` and `mime/multipart` (GO-2026-7037, 7039, 7049, 7051, 7052).

## [1.3.1] - 2026-11-28

### Security

- Both runtime images upgrade `libpam-modules` (CVE-2025-6020) and
  `libzstd1` (CVE-2026-124851) from Debian security updates. These fixable HIGH
  findings failed the Trivy gate on the `v1.3.0` tag, so `v1.3.0` was never
  published to GHCR; `v1.3.1` is the first published 1.3 release.

### Upgrade notes

- `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.3.1` (amd64 and
  arm64). Everything in 1.3.0 below applies; there are no new migrations.
- The same tag publishes `ghcr.io/lithqube/klubhub-promoter-api:v1.3.1`
  (preview).

## [1.3.0] - 2026-11-25

### Upgrade notes

- Migrations 033–035 (DJ: availability, outreach templates, booking
  requests) and Promoter 00014–00017 (email messages, talent contacts, open
  slots, outreach) run automatically on start.
- Booking outreach sends are off until you set
  `OUTREACH_PROVIDER_PERMITS_OUTREACH=true`, and only if your email provider's
  terms allow cold B2B outreach. Until then a send answers
  `422 outreach_not_permitted`. `OUTREACH_MAX_PER_DAY` (default 50) caps sends
  per tenant. See `docs/OUTREACH-PROVIDER.md`.
- No `v1.3.0` image was published for either product: the image builds failed
  the Trivy gate. Use `v1.3.1`.
- KlubHub Promoter is a preview: no versioned Promoter release exists yet.

### Added

- **Availability and booking outreach (Phase 4.10).** DJs publish open
  dates, match them against promoter slots, and send booking requests from
  templates with the EPK attached, with a sent log. Promoters get a Bookings
  page: talent book, open slots, matches, composer and sent log, with replies
  going to the member who sent. Email sending and the document store moved
  out of finance into a shared platform package.
- Release tags publish images: pushing `vX.Y.Z` builds the DJ and Promoter
  images for `linux/amd64` and `linux/arm64`, scans each with Trivy, and
  signs the merged tag.
- Safe self-hosted updates: re-running the installer (or `./klubhub update`)
  now backs up the databases, Garage storage and secrets to
  `.local/backups/<timestamp>/` before pulling new images, records the
  previous version, and prunes dangling images afterwards. `./klubhub backup`
  takes a manual snapshot and `./klubhub rollback` restores the previous
  version (one step back). `./klubhub update --release` (installer `--release`)
  pins the update to the newest `v*` release tag. If a service fails its
  health check after an update, the installer prints the rollback
  instructions. See `docs/SELF-HOSTING.md`. `--release` skips release
  candidates (`-rc` tags); `update <ref>` still installs any tag.
- Tracklists export as plain text as well as the image card.
- Dialogs, sheets, lists, toasts and presses animate, and every animation
  respects reduced motion.

### Fixed

- Social post edits, press-kit settings and gig venue changes no longer lose
  data silently; press-kit saves are serialized and a post locks while it
  saves.
- Promoter door check-ins, offer status and lineup drafts are protected from
  overwrites; the saved-lineup view closes when the conflict ends.
- The phone bottom bar reaches every section.
- Outreach API calls time out, so a dead backend shows an error.
- Go 1.26.11 and `golang.org/x/net` v0.62.0 clear the open govulncheck
  findings; the DJ image no longer bundles npm or corepack (Trivy).

## [1.2.0] - 2026-10-03

### Upgrade notes

- Database migrations 023–032 run automatically on start. Since 1.1.0 they
  add: the finance ledger (023), the storage-key renames below (024, 025),
  rider templates (026, 027), track markers and a reorderable track position
  (028), e-invoice fields and invoice lines (029), expense receipts (030),
  document kinds with a trigger that refuses to change or delete a stored
  document (031) and email reply-to (032).
- **Browsers and scripts that reach the API by a LAN IP or another hostname
  now get 403 on writes** (`POST`/`PUT`/`PATCH`/`DELETE` under `/api/v1`) until
  `CORS_ORIGIN` is set to the exact origin people type, for example
  `CORS_ORIGIN=https://dj.example`. Loopback (`localhost`, `127.0.0.1`,
  `[::1]`) keeps working. This closes DNS rebinding; it is not
  authentication. See `docs/INVOICING.md` and `docs/CONFIGURATION.md`.
- Two JSON keys were renamed to match the storage backend: scheduled posts
  now carry `imageStorageKey` (was `imageMinioPath`) and EPK exports
  `garageObjectKey` (was `minioPath`). The bundled UI is updated; external
  clients of those endpoints must follow. The old database columns are kept
  for one cycle.
- Both Compose files gain an `einvoice` service (an amd64 image, run under
  emulation on Apple Silicon) on the internal network only, and the app gets
  `EINVOICE_URL=http://einvoice:3000`. Without it, e-invoice export answers
  503 and nothing else changes.
- Invoices issued before this release are not archived. After upgrading run
  `docker compose exec app /api -backfill-archive -dry-run`, then the same
  without `-dry-run`. See `docs/INVOICING.md`.
- `scripts/restore.sh` was rewritten with a restore drill and `scripts/RESTORE.md`;
  read it before your next restore. `scripts/install.sh` gained checks, with
  tests.
- Resident Advisor import is on by default; see below.
- `docker-compose.prod.yml` now defaults `IMAGE_TAG` to `v1.2.0` (the old
  `v1.0.1` default was never published). Publish the image with the
  container workflow's `tag_override=v1.2.0` before deploying; until then use
  a `sha-<commit>` tag. See `docs/container-images.md`.

### Added

- **Rider Templates (Phase 4.5).** A new `/rider` page for reusable technical
  and hospitality riders with four free-text sections (technical, hospitality,
  backline, other notes), quick-insert chips, autosave, and attaching a
  template to a gig as a per-gig copy that can be overridden without touching
  the template. The attachment exports as a PDF. New `/api/v1/rider/*` routes
  (`/templates`, `/attachments`, `/attachments/by-gig/{gigId}`,
  `/attachments/{id}/pdf`), migrations 026 and 027 (soft delete, unique
  names), optimistic concurrency on updates (a stale `updatedAt` answers 409
  and the UI offers to reload the latest) and demo support.
- **Tracklist editor.** Add tracks by hand, drag to reorder (or Alt+Up/Down),
  rename a tracklist inline, link it to gigs, and flag tracks as hidden gem,
  unreleased, or played from vinyl or digital. New endpoints `PUT
  /tracklists/{id}`, `GET /tracklists/{id}/gigs`, `POST
  /tracklists/{id}/tracks` and `PUT /tracklists/{id}/tracks/order`; migration
  028. The exported card shows the markers (a hidden gem masks its artist and
  cover), adapts its density to long sets and goes to two columns past 28
  tracks, and the preview scales the 1080×1920 card to fit.
- The dashboard is built from real data (gigs, social queue, tracklists and
  the finance ledger) with explicit loading and failure states per section,
  per-currency income and outstanding invoice balances, and DEMO DATA labels
  on anything still backed by mock data.
- Gigs return their linked venues, contacts and tracklists
  (`GET /gigs/{id}/tracklists` too), answer in the `{ data }` envelope, and
  render the booking PDF with the DJ name from settings (a blank name answers
  422). The gig form and store are concurrency-safe: a stale update shows
  the conflict instead of overwriting another writer's change.
- EN 16931 invoice fields and editable invoice lines, invoice and credit
  note PDF download (`GET /invoices/{id}/pdf`), German legal notes (§ 19
  UStG, reverse charge, outside scope; wording is common practice, not tax
  advice) with `GET /invoices/tax-notes`, and receipts on expense entries
  with a NO RECEIPT filter and an inline entry composer.
- KlubHub Promoter: P3.1 audience CRM (contacts, consent records, segments,
  CSV import and export), with tenant RLS and policy-checked routes; tech-notes
  quick-insert chips on the venue form.

- Factur-X (ZUGFeRD) and XRechnung (CII and UBL) e-invoice export for
  issued invoices and credit notes: `GET /invoices/{id}/einvoice` and
  `/einvoice-check`. A pinned, internal-only `einvoice` generator
  service ships in the Compose files (`EINVOICE_URL`). Every file is
  checked against the EN 16931 and XRechnung rules (KlubHub's own engine, not
  the official KoSIT validator) before it is
  returned; missing data is reported by field. The invoice sheet gains
  an E-INVOICE panel. See `docs/INVOICING.md`.
- Read-only finance documents API (`GET /documents`, `/documents/{id}`,
  `/documents/{id}/download`): downloads are always attachments with
  checksum, `no-store` and `nosniff`; storage keys are never exposed.
- Issuing an invoice or credit note now archives the PDF as issued and,
  when it can be exported, the validated e-invoice XML and its validation
  report. Documents have a `kind` (migration 031) with versions kept per
  kind, and the database refuses to change or delete a stored document.
- `POST /invoices/{id}/email` sends an issued invoice or credit note to
  its customer with the archived PDF and the e-invoice XML attached, with
  a SEND BY EMAIL panel in the invoice sheet. Clients still cannot attach
  arbitrary documents to emails.
- `api -backfill-archive [-dry-run]` archives the PDF and, where possible,
  the e-invoice of invoices issued before archiving existed. It is
  idempotent, and what it creates is marked `uploaded_by: backfill`
  because it is rendered now, not the file produced at the time.
- The invoice sheet has an ARCHIVE panel listing the stored PDF, e-invoice
  XML and validation report with size, checksum and download, and tagging
  documents rendered later by the backfill.
- Invoice emails now carry a reply-to set to the supplier's contact email, so
  customers' answers reach the DJ instead of the platform's sending address
  (migration 032 stores it with the message so retries keep it).
- The New Invoice form is inline above the invoice list instead of a modal,
  like the entry composer. Billing a gig from the gigs page now takes you to
  it with the gig chosen.
- The rider's New Template form is inline in the templates pane, in the
  editor's place, instead of a modal. Escape closes it only while it is empty,
  so a half-written template is never thrown away by accident.
- Resident Advisor import is part of the open-source build and on by default
  (EPK import panel and RA link, gig import). Set `FEATURE_RA_IMPORT=false` to
  turn it off; the installer has `--no-ra-import`. The browser demo and the
  frontend-only mock server, which have no RA endpoints, still start with it
  hidden. `docs/EDITIONS.md` and `docs/CONFIGURATION.md` are updated.

- **Phase 5 — Finance: earnings ledger (FIN-01–07, FIN-09).** The
  Finance page's Earnings panel now ships the full income / expense
  ledger (FIN-01, FIN-02), gig-linked auto-income when a gig's
  `payment_status` transitions to `paid` (FIN-03), persistent
  reconciliation prompts when the source gig's fee or currency changes
  or the gig reverts from paid (FIN-04, FIN-05), multi-currency
  monthly/yearly summaries with no cross-currency conversion (FIN-06,
  FIN-09) and per-gig / per-month / per-year P&L (FIN-07). New Go
  endpoints under `/api/v1/finance/entries`, `/summary`, `/profit-loss`
  and `/reconciliations`; new Pinia `useEarningsStore`; new
  components `EarningsWorkspace`, `EntryFormDialog`, `EntryList`,
  `EntrySummary`, `EntryProfitLoss`, `EntryReconciliationPanel` and
  `EntryReconciliationDialog`. All ledger money is handled as integer
  minor units in **JPY-aware** form (no fractional units, no float
  math). FIN-10 stays explicitly out of scope: no tax/VAT amounts are
  computed or shown anywhere in the Earnings panel.
- **`dj-ci.yml`**: KlubHub DJ's own CI gate. Go vet and `-race` tests for
  the DJ packages (`gig`, `epk`, `finance`, `social`, `tracklist`, `ra`,
  `settings`, `artwork`, `contact`, `venue`, `cmd/api`), govulncheck
  scoped to `cmd/api`, and DJ lint, typecheck and unit tests through
  `pnpm nx`. Previously these ran only on a developer's machine, or in CI
  only incidentally when a change also touched Promoter or shared files.
  DJ end-to-end (`apps/dj-e2e`) is not yet wired in: its Playwright
  `webServer` re-invokes `nx run @dev/dj:serve-static` on top of the one
  Nx's own task graph already starts, which races an unrelated
  `@dev/ui:build-static` inference and is flaky independent of this
  change.
- `containers-ci.yml` now scans the DJ image with Trivy (fails on fixable
  HIGH/CRITICAL), publishes an SPDX SBOM, and signs the published image
  with cosign (keyless, GitHub OIDC) — the same checks `promoter-ci.yml`
  already runs for the Promoter image. Still arm64-only.

- **Browser-only demo at [klubhub.io/demo](https://klubhub.io/demo/).** The
  app can be built as a static SPA with `NUXT_DEMO=1`
  (`pnpm nx run @dev/dj:build-demo` writes `dist/demo`). An in-browser API
  (`apps/dj/app/demo`) answers every `/api/v1` call from fictional sample
  data kept in the visitor's `localStorage`, with a banner and a
  **Reset demo** button. No request reaches the Go API or any third party.
  The invoicing rules now live in `apps/dj/shared/finance-mock`, shared by
  the demo and the Nitro dev mocks. The Pages workflow builds the demo and
  publishes it under `/demo/`, and the site links to it. Normal dev and
  production builds are unchanged. See [`docs/DEMO.md`](docs/DEMO.md).
- A general edition feature-flag mechanism: `Features` in the API config
  (`FEATURE_*` env vars), `runtimeConfig.public.features` with the
  `useFeatures()` composable in the UI, and one registry of licensed
  features in `apps/dj/app/utils/features.ts`. `GET /api/v1/health` now
  also returns a `features` map.

### Changed

- The klubhub.io site and README now describe the business model: everything
  built is free and open source (MIT), and hosted editions (KlubHub Cloud,
  Promoter Cloud) are planned for what needs servers. The feature list adds
  e-invoices and expenses with receipts, the "KlubHub DJ PRO commercial
  licence" row is gone, and a test keeps prices off the page.

- README, `docs/INDEX.md` and `CLAUDE.md` synced to the current state
  of the repo: the project structure tree now shows `apps/promoter`,
  `libs/ui`, `api/cmd/promoter` and `api/internal/promoter` (previously
  DJ-only); the Node prerequisite corrected to 22.x (matches CI, was
  20.x); the `IMAGE_TAG=v1.0.1` publication caveat corrected to name
  the actual unpublished tag and the real one (`1.0.1`); the browser
  demo (`klubhub.io/demo`) linked from the README for the first time;
  `docs/INDEX.md` gained `container-images.md`, `INVOICING.md`,
  `DESIGN.md`, `github-pages.md` (all existed but weren't indexed) and
  a KlubHub Promoter self-hosting pointer; `CLAUDE.md`'s project-state
  summary (previously five months stale — still said Phase 4 was next
  and Promoter was "branch work") updated to the current phase status.

- **`PROMOTER_TAG` is now required** in `docker-compose.promoter.yml` (no
  default). It previously defaulted to `v0.1.0`, which was never
  published — only `sha-<commit>` tags exist — so a manual
  `docker compose -f docker-compose.promoter.yml up` without an explicit
  tag failed to pull with no clear reason. It now fails immediately with
  a message pointing at [`docs/SELF-HOSTING.md`](docs/SELF-HOSTING.md#klubhub-promoter--self-hosting-preview).
  The one-line installer already resolved this correctly and is
  unaffected.
- klubhub.io's KlubHub Promoter badge changed from "COMING SOON" to
  "SELF-HOSTING PREVIEW": Promoter has been installable via the one-line
  installer since 2026-09-27.
- Corrected several places where the README, `.planning/ROADMAP.md` and
  the self-hosting docs had fallen behind the shipped code: the
  dashboard and Finance per-page status table, the Roadmap's "Now:
  Phase 5" line, `.planning/ROADMAP.md`'s Phase 0.5/4/9 status markers
  (each contradicted their own detail sections), and `IMAGE_TAG`
  guidance in `docs/SELF-HOSTING.md`, `docs/container-images.md` and
  `docs/PRODUCTION.md`, which named the wrong default (`v1.0.0`,
  no-longer-published) and the wrong reason (a 403 access issue) for
  the current one (`docker-compose.prod.yml` defaults to `v1.0.1`,
  which was never published; `1.0.1`, no `v`, is the real tag).

- Finance hardening from an audit of all 19 findings: payment and email
  paths, concurrency on edits and ordering, a Host allowlist for unsafe API
  requests (see the upgrade notes), restore script improvements and frontend
  quality fixes.
- Dependency patch for the `devalue` runtime security advisories.

### Fixed

- XRechnung files for invoices outside the scope of VAT (category O) now carry a
  VAT rate of 0 on the tax breakdown, as XRechnung rule BR-DE-14 requires.
  Found by running the official KoSIT validator over the golden files; the
  `einvoice-golden` CI job now does that on every change.
- Storing a second version of a document failed with "updated by another
  writer": the old version is now demoted before the new one is inserted.

- `apps/dj-e2e`'s `serve-static` served an empty `apps/dj/dist` instead
  of the app: `nuxt build --prerender` (`build-static`) writes to
  `apps/dj/.output/public`, so every request returned a bare directory
  listing. `apps/dj-e2e/src/example.spec.ts` was a stale scaffold
  placeholder asserting an `<h1>` containing "Welcome", which the
  dashboard has never had; it now checks the page's real title.
- `apps/dj/app/pages/index.vue`: two unused helper functions and two
  `v-if`/`v-for` on the same element (now wrapped in `<template v-if>`),
  the pre-existing lint errors that would have made `dj-ci.yml` red from
  its first run.


## [1.1.0] - 2026-09-25

### Phase 5 — Finance: invoicing, payments, agreements, email

Additive for existing modules: no existing endpoint changes shape. New
database migrations 011–022 run automatically at API start. The
invoicing contract (JSON shapes, endpoints, VAT rules, extension points)
is [`docs/INVOICING.md`](docs/INVOICING.md); background and diagrams are in
[`docs/release-notes/v1.1.0-phase5.md`](docs/release-notes/v1.1.0-phase5.md).

This is product functionality, not tax advice: have an accountant review
the legal wording printed on invoices for each market you invoice in.

#### Added

- **Invoicing UI** on the Finance page: invoice list with status filters
  (draft, issued, overdue, paid, void); create a draft from a gig in two
  or three clicks; detail sheet with editable *Bill to* and *Tax*, a
  pre-issue checklist, balance (outstanding, net payable, withheld,
  received, pending), payment ledger, and credit note / correct / cancel
  with confirmation. Invoice entry point in the gig form.
- **EU/US invoice compliance**:
  - Customer (bill-to) party on every invoice, pre-filled from the gig's
    promoter contact and frozen at issue. Contacts gain address, country,
    VAT ID, tax ID and business flag.
  - VAT treatment per invoice — domestic, EU reverse charge, exempt
    (small business), outside scope, US sales tax, none — suggested from
    supplier and customer country and VAT ID, with the matching legal note
    and a per-rate tax breakdown. Billing profiles gain
    `vat_exempt_small_business` and `default_vat_rate_bps`.
  - Pre-issue validation (`GET /invoices/{id}/issue-check`); issuing an
    incomplete invoice returns `422 not_issuable` with a problem list.
  - Gap-free numbering: drafts are unnumbered, numbers are allocated at
    issue per `(prefix, currency)` series under an advisory lock.
  - Credit notes (`CN` series) reverse an issued invoice; *correct* issues
    a credit note plus a replacement draft.
  - Artist withholding: net payable drives balances, "paid" and the gig's
    `payment_status`, which now syncs automatically from payments.
- **Payments**: deposits, partial payments and refunds with enforced
  limits — no over-collection, refunds never exceed receipts, same
  currency as the invoice, only on issued/paid invoices.
- **Agreements**: versioned templates and per-gig instances with a
  two-party signing workflow; signing is rejected once cancelled,
  expired, completed, already signed by that role, or for a role that
  isn't required.
- **Documents**: versioned storage on Garage S3 with SHA-256 checksums.
- **Invoice PDFs** via `codeberg.org/go-pdf/fpdf` with an embedded DejaVu
  font (full UTF-8): customer, supply date, VAT note, breakdown,
  withholding and credit-note references.
- **Transactional email outbox** delivered through
  [Plunk](https://github.com/useplunk/plunk) (hosted or self-hosted via the
  opt-in [`docker-compose.email.yml`](docker-compose.email.yml) and
  [`scripts/plunk-bootstrap.sh`](scripts/plunk-bootstrap.sh)). Rows are
  claimed with `FOR UPDATE SKIP LOCKED`, stuck sends are re-queued, and
  retries back off with an attempt cap. Email endpoints are mounted only
  when `PLUNK_BASE_URL`, `PLUNK_PROJECT_ID` and `PLUNK_API_KEY(_FILE)` are
  all set.
- **Website** (klubhub.io): full current feature set and an Editions
  section (self-hosted now; licensed and hosted editions coming soon).

#### Changed

- Webfonts rebuilt from Google Fonts (OFL) with Latin Extended-A/B and
  Additional coverage, so names such as "Łukasz" or "Perić" no longer fall
  back to the system font. Inter is now `Inter[wght].woff2` (the previous
  file had no slant axis).
- Finance `500` responses no longer include raw database errors.

#### Fixed

- Finance routes were never mounted in the API server; they are now
  served under `/api/v1/finance`.
- Invoice creation and correction crashed (nil-pointer scan) and called an
  undefined SQL function.
- Agreement-instance and email creation failed on NULL text columns
  (migration 019).
- `docker-compose.email.yml`: the Plunk API key secret was never mounted
  and Plunk sat on a different network from the app.
- SMTP header injection via CR/LF in subject, names or addresses.
- `scripts/typecheck-phase5.sh` reported success when vue-tsc never ran.

#### Upgrade notes

- Back up the database before upgrading; migrations 018–022 alter
  invoices, contacts and billing profiles and back-fill existing rows.
- Existing draft invoices lose their pre-assigned number (numbers are now
  allocated at issue) and need a customer and VAT treatment before they
  can be issued; the pre-issue checklist lists what's missing.
- Fill in your billing profile (address, country, VAT ID where
  applicable) before issuing invoices.

#### Verification

- `pnpm nx run api:test` — all Go packages green with `-race`, including
  real-Postgres integration tests (testcontainers) and a migration
  up/down/up round trip.
- `pnpm nx test @dev/dj` — 316/316 Vitest.
- `node --test apps/site/site.test.mjs` and `responsive.test.mjs` green.

## [1.0.1] - 2026-09-19

### Runtime, CI, and onboarding fixes since v1.0.0

This release hardens the runtime contract, the CI pipeline, and the
newsletter onboarding flow. No breaking changes. The Compose runtime,
GHCR image name (`ghcr.io/lithqube/klubhub-dj-api`), and the static site
contract are unchanged.

#### Fixed

- **Compose runtime**: renamed the service `api` → `app` and rewired
  the dev/prod contract. The dev compose binds `0.0.0.0:8080` inside
  the container and maps to host `127.0.0.1:8080:8080`; the prod
  compose pulls the per-product image `ghcr.io/lithqube/klubhub-dj-api`
  and serves the frontend at `/` (`SERVE_FRONTEND=true`). Dev and prod
  use distinct compose project names, distinct volumes, and no fixed
  `container_name` so both can coexist on the same host.
  (PR #5, commit `3842419`)
- **GitHub Pages build**: the `build` job now binds to the
  `github-pages` environment so it can read `PLUNK_PUBLIC_KEY` from
  environment secrets. PR builds skip the secret and use the inline
  placeholder `pk_ci_pr_preview_only_do_not_subscribe`. Fixes the
  empty-`PLUNK_PUBLIC_KEY` failure observed on the post-merge workflow
  run. (PR #9, commit `e40ea7f`)
- **Plunk welcome workflow**: the static site's newsletter signup now
  fires `event: 'klubhub.subscribed'` (a namespaced custom event)
  instead of relying on Plunk's documented `contact.subscribed` system
  event, which does not fire on contact upserts created via
  `POST /v1/track`. The Plunk workflow's trigger event name must be
  renamed to `klubhub.subscribed` in the Plunk UI for the welcome to
  fire. (PR #11, commit `1290340`)
- **Newsletter signup mobile layout**: the static site newsletter
  form is now responsive on mobile viewports. (PR #10, commit
  `c1549b3`)
- **GitHub Pages site copy**: replaced em dashes with commas in
  recipient-facing copy on the static site (page title, og:title,
  newsletter lede) for cleaner rendering across older email and
  RSS clients. (PR #12, commit `afb468c`)
- **Plunk newsletter key wiring**: the static site fails closed if
  `PLUNK_PUBLIC_KEY` is missing, placeholder, or the wrong prefix
  (`sk_*`). The PK is injected into `<meta name="plunk-public-key">`
  at build time; the SK is mounted as a Docker secret consumed via
  `PLUNK_SECRET_KEY_FILE` and never enters the repo. (PR #7, commit
  `8749bb4`)
- **Module contracts wired to the existing product**: the gig, epk,
  tracklist, and social modules now talk to the live Go API instead
  of local mocks. `apps/dj/app/stores/{gig,epk,tracklist,social}.ts`
  use the real fetch endpoints; `apps/dj/app/composables/useTracklist.ts`
  uses the live tracklist contract; `apps/dj/app/pages/{index,finance,social}.vue`
  consume the real APIs. New contract tests at
  `api/internal/{gig,epk,tracklist}/contract_test.go` cover the
  handler-to-service boundary. Followup commit `8fee098` hardens the
  gig service to return 404 on `ErrNotFound`, the social store to map
  snake_case responses, and the gig detail query to join venues and
  contacts in a single round-trip. (PR #13, commits `f5fce61`,
  `8fee098`)

#### Changed

- Default production image tag in `docker-compose.prod.yml` bumped
  from `v1.0.0` to `v1.0.1`. Operators override with `IMAGE_TAG`.
- `package.json` version bumped to `1.0.1`.
- `scripts/release-day-check.sh` default `KH_VER` bumped to `v1.0.1`.
- `scripts/test_stack_setup.py` assertion updated to pin the new
  default tag (`v1.0.1`).

#### Known gaps (not blockers)

- **GHCR publish for `v1.0.1`** is not yet complete at the time of
  this entry. The default `IMAGE_TAG=v1.0.1` will pull successfully
  only after `ghcr.io/lithqube/klubhub-dj-api:v1.0.1` is published.
  Triggered via `gh workflow run containers.dj.yml --ref main -f
  tag=v1.0.1` post-merge.
- **Plunk workflow trigger rename**: an operator action in the Plunk
  UI is required to rename the trigger event name from
  `contact.subscribed` to `klubhub.subscribed`. Zero executions have
  run, so the rename is allowed.
- **Plunk onboarding template body**: the live Plunk copy has a
  stray `;` in its footer paragraph that the local repo file does
  not. Edit the Plunk copy to match `apps/site/emails/onboarding.html`.

## [1.0.0] - 2026-09-16

### Hardening for the first public release

This is the first publicly consumable cut of KlubHub DJ. The feature
set mirrors `docs/v1-release-plan.md`; this entry records only the
shipping hardening work that happened between the last feature
branch and the v1.0.0 tag.

#### Added

- A GitHub Actions image-publish workflow under `.github/workflows/`
  (now `containers-ci.yml`): arm64 image publish to GHCR on push to
  main, with a post-build sanity check that fails the job if any
  non-arm64 platform is present in the published manifest. This entry
  previously also listed a `ci.yml` (lint, typecheck, unit tests,
  govulncheck, pnpm audit) and a `scan.yml` (gitleaks + CodeQL); neither
  was ever added, so KlubHub DJ's own Go and frontend packages had no CI
  gate until `dj-ci.yml` (below, unreleased).
- `.dockerignore` at root, `api/`, and `apps/dj/`, scoping the build
  context so tracked secrets (`.env`, `garage.toml`, `backups/`)
  cannot accidentally end up in a published image layer.
- `apps/dj/server/api/v1/gigs/calendar.ics.get.ts` and
  `apps/dj/server/api/v1/gigs/[id]/pdf.get.ts` now refuse to run
  in production without `NUXT_PUBLIC_API_BASE` (returns 503).
- `scripts/backup.sh`, `scripts/restore.sh` rewritten to fail closed,
  use standard AWS-CLI env vars, and run with the prod compose
  file/project.
- `scripts/garage-bootstrap.sh` (new, idempotent).
- Testcontainers integration coverage for the complete Gig lifecycle against
  PostgreSQL 16 with all embedded Goose migrations applied.
- Bruno API smoke collection under `tests/bruno/` with 11 requests covering
  health, settings, tracklists, gigs/calendar security, EPK, and social APIs.

#### Changed

- `api/Dockerfile` runtime base pinned by digest
  (`gcr.io/distroless/static-debian12:nonroot@sha256:52dcfbab…`).
- `cmd/api/main.go` splits `main()` and `run()`, adds `-healthcheck`
  CLI flag, wires `srv.Shutdown` with a bounded `SHUTDOWN_TIMEOUT_SEC`
  (default 30 s).
- `gig.Handler` validates calendar/PDF bearer tokens via
  `crypto/subtle.ConstantTimeCompare` against `config.ICALSecret`
  (env-injected; required). The legacy placeholder literal
  `ICAL_SECRET` is rejected.
- `social` package: server-side state store (single-use, 10-minute
  TTL, cookie-bound), sanitized transport errors
  (`SanitizeTransportError`), and zero-write guarantees on every
  OAuth failure path.
- `platform/http.Middleware` enforces a 50 MiB absolute request ceiling;
  JSON/media handlers enforce tighter route-specific caps. All `http.Server` timeouts
  (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`,
  `IdleTimeout`) are set from config.
- `docker-compose.yml` now declares `stop_grace_period` for the api
  and frontend services, matches the API's `SHUTDOWN_TIMEOUT_SEC`.
- Garage is the sole supported object-storage service. Runtime configuration
  uses `S3_*`; legacy `MINIO_*` aliases were removed. `minio-go` remains only
  as the S3 protocol client library.
- `apps/dj/nuxt.config.ts` removes `icalSecret` from
  `runtimeConfig.public` (the secret is server-side only) and
  refuses to build a production image without `NUXT_PUBLIC_API_BASE`.
- `apps/dj/server/api/v1/epk/content.put.ts` no longer fake-200s
  in production; the entire directory is renamed to `v1.mock/` and
  excluded from production bundles via the `build:before` hook
  (Plan D).

#### Fixed

- `internal/platform/migrations/006..010_*.sql` — Go migrations
  had been suffixed `005b..005f_*.sql`; Goose's integer parse
  rejects nonnumeric prefixes, so the API crashed on startup.
  Renumbered to contiguous `006..010`.
- API healthcheck no longer uses `wget` against a scratch image
  (the runtime is distroless). Switched to a CLI flag
  `-healthcheck` invoked from compose as `CMD ["-healthcheck"]`.
- MusicBrainz client uses bounded body reads; replaced unbounded
  `http.Get` with `artworkClient` (timeout, no redirects, 5 MiB
  cap).
- `scripts/{backup,restore}.sh` no longer rely on `--no-verify-ssl`,
  hard-coded `--access-key` / `--secret-key` flags, or `|| true`
  error suppression.
- Manual artwork URLs now use Garage-compatible presigning rather than a
  hard-coded legacy `localhost:9000` URL.

#### Security

- Two security bugs caught in code review of B.4 — both fixed in the
  same PR:
  - DoS via missing-cookie state consumption.
  - Sanitization bypass in the 429 worker branch.
- Calendar/PDF tokens were a fixed literal in source. Now
  env-injected, constant-time compared, and the legacy placeholder
  literal is rejected.

## [0.x] Internal milestones

Pre-public development cycles. See git history and `.planning/`.
