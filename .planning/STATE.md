---
gsd_state_version: 1.0
milestone: v1.0
milestone_name: milestone
current_phase: 7-tour-manager
current_plan: not started
status: ready_to_plan_phase_7
last_updated: "2026-12-30T12:00:00Z"
progress:
  total_phases: 18
  completed_phases: 14
  total_plans: 52
  completed_plans: 52
---

# Session State

## Project Reference

See: .planning/PROJECT.md

## Position

**Milestone:** v1.0 milestone
**Current phase:** 7-tour-manager (not started)
**Current plan:** not started
**Completed phases:** 00, 0.5 (Garage S3), 01, 1.5, 1.5.5 (Kinetic HUD), 02, 03, 04 (Gig Tracker), 4.5 (Rider Templates), 4.9 (RA Integration), 04.10 (Availability & Outreach, 2-sided), 05 (Finance Tracker), 06 (Release Planner), 09 (Production Hardening)
**Not started / deferred:** 4.8 (Spotify, documented for later), 5.5 (US invoicing, documented for later), 7, 8
**Status:** **Phase 6 (Release Planner) shipped in v1.4.0 (2026-12-22)**, 5/5 plans; still open: editing and deleting a release in the app (REL-01, API only today). **Phase 04.10 (Availability & Outreach) shipped 2026-10-21, merged to `main` via PR #49 on 2026-10-23** — both sides (DJ app + promoter app), 5/5 plans, 58 new tests, chromium e2e green. **Outreach sending is now GATED (2026-10-23, commit 56c7a52):** booking requests/offers are cold B2B outreach and hosted Plunk's ToS §5 prohibits that outright, so both send paths fail closed behind `OUTREACH_PROVIDER_PERMITS_OUTREACH=true`. Outreach reads and finance email are unaffected. An operator must attest a permitted provider (self-hosted Plunk, or a provider allowing opted-out B2B) — see `docs/OUTREACH-PROVIDER.md`. Also shipped earlier: Phase 5 (Finance Tracker, PR #34/#35, 2026-09-28), Phase 4.5 (Rider Templates, v1.2.0, 2026-10-03), Phase 4 (Gig Tracker, PR #17/#18). Next: Phase 7 (Tour Manager) — needs `/gsd:discuss-phase 7` then `/gsd:plan-phase 7`; no phase directory yet.

**KlubHub Promoter (tracked outside GSD, in `.claude/plans/`):** P0–P2 done; P3.1 Audience CRM done (PR #33, 2026-09-28); P3.2–P3.5 (email platform, campaigns, social assets, attribution) not started — see `.claude/plans/promoter-p3-audience-promotion.plan.md`. 04.10 also delivered the front half of promoter P4 (Offers).

## Completed Phases Summary

- **Phase 00 — Infrastructure**: 4/4 plans complete (2026-03-14)
- **Phase 0.5 — Garage S3 Storage** (INSERTED): MinIO → Garage swap complete (2026-04-27)
- **Phase 01 — Tracklist Image Generator**: 5/6 plans complete (01-06 text export pending) (2026-03-16)
- **Phase 1.5 — Design System Foundation**: 7/7 plans complete (2026-03-22)
- **Phase 1.5.5 — Kinetic HUD UI Migration**: full app redesign complete (2026-04-27)
- **Phase 02 — Social Media Scheduler**: 7/7 plans complete (2026-03-22)
- **Phase 03 — EPK / Press Kit Builder**: 7/7 plans complete (2026-03-23)
- **Phase 04 — Gig Tracker**: 5/5 plans complete; shipped via PR #17/#18. GigReader interface defined in model.go (stable contract for Finance/Tour/EPK)
- **Phase 05 — Finance Tracker**: shipped 2026-09-28 via PR #34 (FIN-01..07/09 earnings ledger) + #35 tests; follow-up invoices/agreements/email per .hermes/plans/2026-09-24_213014-phase-5-invoices-agreements-email.md; v1.2.0 (2026-10-03) completed it with EN 16931 e-invoicing, archive and receipts
- **Phase 4.5 — Rider Templates**: complete in v1.2.0 (2026-10-03)
- **Phase 4.9 — RA Integration** (INSERTED): RA client + EPK/gig import landed 2026-09-20 (`7aaa3d5`); open source and on by default since v1.2.0
- **Phase 4.10 — Availability & Outreach** (INSERTED): 5/5 plans, shipped 2026-10-21, merged PR #49 (2026-10-23); sends gated behind provider attestation
- **Phase 09 — Production Hardening**: complete 2026-09-16 (v1.0.0)

## Phase 4.5 — Rider Templates ✅ (complete, v1.2.0 — 2026-10-03)

Requirements (RIDER-01..05, REQUIREMENTS.md §Rider Templates):
- RIDER-01: CRUD named rider templates with four sections (technical / hospitality / backline / other notes), each free-text
- RIDER-02: On gig → `advanced` status, user can select a template; attachment creates a per-gig copy (not a live link)
- RIDER-03: Override any section of the per-gig copy without modifying the source template
- RIDER-04: Export per-gig rider as PDF via existing PDFGenerator; PDF includes DJ name, venue, date, all four sections
- RIDER-05: PostgreSQL storage with soft deletion

Depends on: Phase 04 (Gig Tracker) for gig transition hook + GigReader; Phase 0.5 (Garage) for PDF storage; Phase 03 (EPK) for existing PDFGenerator pattern.

Scope question for plan: do RIDER templates live in the `gig` package (close to gigs) or a new `rider` package? Templates are independent of any single gig, so new package fits better — keeps gig service free of rider business logic.

## Phase 1.5.5 — Kinetic HUD UI Migration ✅

A full pixel-perfect UI migration was performed against the `ui_kits/dj-app/index.html` design prototype:

**What changed:**
- `apps/dj/app/assets/css/styles.css` — ~400 lines of new HUD component classes added inside `@layer components {}`: `.hud-bg`, `.glass`, `.hud-card`, `.bracket-box`, `.pulse-dot`, `.theme-seg`/`.theme-opt`, `.spost*`, `.data-frag`, `.page-header`/`.page-title`/`.page-sub`, `.page-body`, `.tabs-bar`/`.tab-item`, `.prog-track`/`.prog-fill`, `.upload-zone`, `.bar-chart`/`.bar`, `.tx-row`, `.gig-list-row`, `.btn-hud`, `.badge-hud`, `.hud-input`/`.hud-textarea`, `.hud-toggle`, plus all `[data-theme="light"]` overrides
- `apps/dj/app/composables/useTheme.ts` — 3-way theme mode (`dark | system | light`) replacing binary toggle; OS preference listener; `initTheme()` with localStorage persistence
- `apps/dj/app/components/TheNav.vue` — 220px sidebar, corner bracket decoration, 9px nav font, dashed active border, 3-way theme switcher (Moon/Monitor/Sun icons)
- `apps/dj/app/components/TheMobileHeader.vue` — HUD brand bar with 3-way theme toggle, pulse dot, `lg:hidden`
- `apps/dj/app/components/TheBottomNav.vue` — HUD bottom nav with cyan top accent on active, `lg:hidden`
- `apps/dj/app/app.vue` — root div uses `.hud-bg`, z-index layering for scanline overlay
- `apps/dj/app/pages/index.vue` — full Dashboard page: hero gig card, social queue, tracklists, finance widgets
- `apps/dj/app/pages/tracklist.vue` — HUD page header, split-panel edit step (editor left, 380px preview right)
- `apps/dj/app/pages/epk.vue` — split panel: 240px controls + flex-1 live preview
- `apps/dj/app/pages/social.vue` — HUD-styled connect banner, token expiry warning
- `apps/dj/app/pages/gigs.vue` — NEW: gig list with date blocks, accent bars, stat cards
- `apps/dj/app/pages/finance.vue` — NEW: bar chart, transactions, invoices with HUD styling
- `apps/dj/app/components/social/SocialPageHeader.vue` — HUD page-header, pulse dot, `+ NEW POST` CTA
- `apps/dj/app/components/tracklist/TracklistUploadZone.vue` — `.upload-zone.hud-card`, "DROP YOUR DJ HISTORY FILE" copy
- `apps/dj/app/components/tracklist/TracklistHistory.vue` — removed shadcn Table/Button/Dialog; replaced with `.glass` list rows, `.data-frag` chips, `<Teleport>` delete confirm modal
- `apps/dj/server/plugins/playwright.ts` — graceful error catch when Playwright browsers not installed
- `apps/dj/server/api/v1/` — NEW: mock data handlers for all `/api/v1/*` routes (tracklists, social posts/accounts, epk/content, settings)
- `apps/dj/nuxt.config.ts` — proxy rules now conditional on `NUXT_PUBLIC_API_BASE` env var; omitting it routes to Nitro mock handlers instead

## Decisions

- [Phase 01-tracklist-image-generator]: Position column (#) parsed from Rekordbox TSV and stored in database
- [Phase 01-tracklist-image-generator]: Soft delete implemented with TODO for Phase 4 gigs NULL cascade (TRKL-27)
- [Phase 01-tracklist-image-generator]: Storage interface uses io.Reader for MinIO uploads
- [Phase 01-tracklist-image-generator]: UTF-16 LE BOM detection with BOMOverride fallback
- [Phase 01-tracklist-image-generator]: Used two-step flow (upload → edit) instead of three-step to streamline user workflow
- [Phase 01-tracklist-image-generator]: Implemented TrackcardPreview as shared component for both live preview and render target
- [Phase 01-tracklist-image-generator]: Applied artwork polling that skips manual tracks to prevent overwriting user overrides
- [Phase 01-tracklist-image-generator]: Stored user settings via PUT /api/v1/settings endpoint for persistence across sessions
- [Phase 01-tracklist-image-generator]: Used $fetch (Nuxt built-in) for all API calls with consistent error handling
- [Phase 01-tracklist-image-generator]: Implemented artwork fetch pipeline (Spotify → Discogs → MusicBrainz/CAA) with MinIO cache and worker pool
- [Phase 01-tracklist-image-generator]: Implemented Playwright screenshot pipeline with Nitro plugin singleton, screenshot API route, Go generate-image endpoint
- [Phase 00-infrastructure]: TOKEN_ENCRYPTION_KEY uses :? (error if empty) — no safe default, must be set explicitly
- [Phase 00-infrastructure]: NUXT_PUBLIC_API_BASE used in routeRules proxy target to resolve correctly within Docker network
- [Phase 00-infrastructure]: Dev overlay uses profiles: [prod-only] to exclude api/frontend from local dev startup
- [Phase 00-infrastructure]: goose migration files use single-file convention (001_name.sql with Up/Down sections) not separate .up.sql/.down.sql files
- [Phase 00-infrastructure]: DBPinger and StorageHealthChecker interfaces allow health handler to be unit-tested without Docker
- [Phase 1.5-design-system-foundation]: Use @tailwindcss/vite Vite plugin (not @nuxtjs/tailwindcss module) — Tailwind v4 recommended approach
- [Phase 1.5-design-system-foundation]: All design tokens in @theme CSS block — Tailwind v4 CSS-only configuration, no tailwind.config.ts
- [Phase 1.5-design-system-foundation]: Fonts downloaded to public/fonts/ from GitHub source repos (not npm packages) — no CDN dependency
- [Phase 1.5-design-system-foundation]: All --radius tokens set to 0px — enforces zero rounded corners for Cyberpunk HUD aesthetic
- [Phase 1.5-design-system-foundation]: nav-item-active uses dashed border all 4 sides (not solid fill, not left-only) — per mockup sidebar active state
- [Phase 1.5-design-system-foundation]: PRESETS in design-tokens.ts are image-generation colors only — separate from CSS UI theme tokens in styles.css (no overlap)
- [Phase 1.5-design-system-foundation]: Pinia stores use setup function (composition API) style — not options API
- [Phase 1.5-design-system-foundation]: abortController in useTracklistStore is private (not returned) — internal implementation detail for cancellable uploads
- [Phase 1.5-design-system-foundation]: storeToRefs() enforced for reactive store destructuring — raw destructuring (const { step } = store) destroys reactivity
- [Phase 1.5-design-system-foundation]: TrackcardPreview.vue uses withDefaults(defineProps<Props>()) TypeScript-generic style — more compact than runtime props for orchestrators
- [Phase 1.5-design-system-foundation]: colors computed once in TrackcardPreview.vue orchestrator, passed as prop — avoids re-importing PRESETS in sub-components
- [Phase 1.5-design-system-foundation]: TrackcardPreviewPanel.vue uses bg-surface-container (opaque) per mockup spec override — not glass-panel
- [Phase 1.5]: Progress bars use fake increment timers since API has no streaming; upload: 0-85% on interval then 100% on success; export: indeterminate pulse
- [Phase 02-social-media-scheduler]: useSocialPostForm uses computed() for djName access — storeToRefs() incompatible with vi.mock plain object in tests
- [Phase 02-social-media-scheduler]: retryPost() updates individual post in-store by index splice rather than full reload to avoid loading flash
- [Phase 02-social-media-scheduler]: createPost() calls loadPosts() after POST to keep store in sync with server state
- [Phase 02-social-media-scheduler]: UNIQUE constraint on social_accounts(platform) added in migration 003 (not 001) to enable ON CONFLICT upsert
- [Phase 02-social-media-scheduler]: Two-level interface stack: handler→serviceIface, service→repoIface for independent mock testing without testcontainers
- [Phase 02-social-media-scheduler]: ValidateImage order: MIME → size → dimensions — cheapest checks first for fast rejection
- [Phase 02-social-media-scheduler]: parseDateTimeLocal uses time.LoadLocation + ParseInLocation for IANA timezone-aware UTC conversion
- [Phase 02-social-media-scheduler]: dotColorForStatus extracted to socialCalendarUtils.ts (not inline export from SFC) — Vue script setup does not allow named exports
- [Phase 02-social-media-scheduler]: SocialCalendarView accepts optional month prop for deterministic test rendering without mocking Date.now()
- [Phase 02-social-media-scheduler]: data-testid attributes on submit-btn, retry-btn, download-btn, post-card, failed-card, next-slot-card for deterministic test queries
- [Phase 02-social-media-scheduler]: ~ alias added to vitest.config.ts resolve.alias — needed for component imports using Nuxt ~ convention to resolve in test environment
- [Phase 02-social-media-scheduler]: Worker uses workerRepoIface/instagramIface/storageIface thin interfaces for full-mock unit testing without testcontainers
- [Phase 02-social-media-scheduler]: signal.NotifyContext added in main.go for SIGTERM/SIGINT — ensures worker goroutine exits cleanly on container shutdown
- [Phase 02-social-media-scheduler]: Worker.tick swallows RateLimitError (returns nil) — stops tick loop early without propagating error
- [Phase 02-social-media-scheduler]: lastExportStoryPath/lastExportSquarePath refs track export result in TracklistExporter; CTA only visible after successful export, cleared on each new export attempt
- [Phase 02-social-media-scheduler]: navigateTo('/social?imageId=...') with nextTick scroll to [data-compose-panel] used for cross-page prefill flow from TracklistExporter to SocialPostCompose
- [Phase 02-social-media-scheduler]: Option 1 chosen for gap #19 closure: remove dead code and update verification truth (not implement active PNG→JPEG conversion) — URL-based uploads accept PNG natively
- [Phase 1.5-design-system-foundation]: index.vue is a full Dashboard page (not a /tracklist redirect) — positive deviation; Dashboard is the correct entry point
- [Phase 1.5-design-system-foundation]: Responsive shell: TheNav sidebar hidden lg:flex + TheMobileHeader + TheBottomNav for mobile — dual-layout pattern at lg breakpoint
- [Phase 1.5-design-system-foundation]: min-h-dvh used in app.vue root element instead of min-h-screen — avoids mobile-browser-chrome viewport bug
- [Phase 03-epk-press-kit-builder]: Singleton epk_content row enforced at DB level via CREATE UNIQUE INDEX ON epk_content ((true)) — constant expression prevents >1 row
- [Phase 03-epk-press-kit-builder]: UpsertContent CASE WHEN value != '' preserves existing text fields when caller passes empty string (nil pointer = no update intent)
- [Phase 03-epk-press-kit-builder]: JSONB fields (gig_highlights, press_quotes, photo_paths, section_visibility) replace fully on each upsert — no partial JSONB merge
- [Phase 03-epk-press-kit-builder]: EPK unit tests use hand-written mockRepo (interface-substitution) — no testcontainers, no pgxmock — consistent with social service_test.go pattern
- [Phase 03-epk-press-kit-builder]: Thin storageIface (contentType string) + StorageClientAdapter bridges storage.Client (minio.PutObjectOptions) — service layer free of minio import
- [Phase 03-epk-press-kit-builder]: settingsServiceAdapter maps GetOrCreate+Update to GetSettings+UpdateSettings — zero coupling changes to settings package
- [Phase 03-epk-press-kit-builder]: renderInline strips bold/italic/link markers to plain text — fpdf v0.11.1 MultiCell has no per-run font switching within a single call
- [Phase 03-epk-press-kit-builder]: RemoveObject added to storage.Client as wrapper — required for EPK photo delete and export delete operations
- [Phase 03-epk-press-kit-builder]: saveStatus is a plain ref (not computed) — allows direct mutation from both store and useEpkAutosave composable
- [Phase 03-epk-press-kit-builder]: useEpkAutosave sets store.saveStatus directly (not storeToRefs) — composable is internal collaborator, not consumer
- [Phase 03-epk-press-kit-builder]: Direct store property access via ref/watch (not storeToRefs) in EPK components — storeToRefs incompatible with vi.mock plain objects in tests
- [Phase 03-epk-press-kit-builder]: Explicit Vue imports in EPK components (not Nuxt auto-imports) — required for vitest component resolution
- [Phase 03-epk-press-kit-builder]: @ alias added to vitest.config.ts pointing to app/ — resolves @/lib/utils in UI components during tests
- [Phase 03-epk-press-kit-builder]: EpkSocialLinksSection and EpkContactInfoSection call settings API directly — social_links/contact_info live in user_settings, not EPK content endpoint
- [Phase 03-epk-press-kit-builder]: Import from Gigs stub visible but disabled with title tooltip — deferred until Gig Tracker phase
- [Phase 03-epk-press-kit-builder]: EPK inserted between SOCIAL and GIGS in both nav components; TheBottomNav replaces FINANCE with EPK keeping 5 items
- [Phase 1.5.5-kinetic-hud]: Proxy in nuxt.config.ts is now conditional on NUXT_PUBLIC_API_BASE — when unset, Nitro serves mock handlers from server/api/v1/
- [Phase 1.5.5-kinetic-hud]: Mock data handlers at server/api/v1/{settings,tracklists,social,epk} serve all API routes for frontend-only dev
- [Phase 1.5.5-kinetic-hud]: Playwright plugin in server/plugins/playwright.ts now wraps launch() in try/catch — graceful warn instead of crash when browsers not installed
- [Phase 1.5.5-kinetic-hud]: ThemeMode expanded to 'dark' | 'system' | 'light' — 3-way switcher; useTheme exports both mode (user choice) and theme (resolved DOM value)
- [Phase 1.5.5-kinetic-hud]: TracklistHistory replaced Table/Button/Dialog shadcn components with native HUD HTML — no shadcn dependency in history list
- [Phase 1.5.5-kinetic-hud]: gigs.vue and finance.vue are new pages with static mock UI data — wired to real API in Phase 4 (Gig Tracker) and Phase 5 (Finance Tracker)
- [Phase 0.5-Garage]: Garage (https://Garage.deuxfleurs.fr/) replaces MinIO as the S3-compatible object storage layer. Garage is open-source, actively maintained, and S3 API-compatible with the existing minio-go client — no application code changes needed. All MINIO_* env vars get S3_* equivalents with MINIO_* aliases preserved for backward compatibility.
- [Phase 00.5]: Garage (https://Garage.deuxfleurs.fr/) replaces MinIO as the S3-compatible object storage layer. Garage is open-source, actively maintained, and S3 API-compatible with the existing minio-go client — no application code changes needed. All MINIO_* env vars get S3_* equivalents with MINIO_* aliases preserved for backward compatibility.
  - [Phase 04-gig-tracker]: GigReader interface defined in model.go with concrete implementation in service.go — Stable contract for downstream modules (Finance Tracker, Tour Manager, EPK-10 Import) to consume gig data without coupling to implementation details
  - [Phase 04-04-gig-tracker-frontend]: useGigStore uses Pinia setup function with storeToRefs for reactive store destructuring — consistent with DSYS-07 pattern established in Phase 1.5
  - [Phase 04-04-gig-tracker-frontend]: GigCalendarView shows up to 3 colored dots per day with +N overflow indicator — clean calendar display for busy months
  - [Phase 04-04-gig-tracker-frontend]: GigFormDialog confirms before transitioning to cancelled status — terminal state cannot be undone

## Session Log

- 2026-03-14: STATE.md regenerated by /gsd:health --repair
- 2026-03-14: Completed 00-02 (Docker Compose stack + Nuxt proxy config)
- 2026-03-14: Completed 00-03 (HTTP layer: chi router, health endpoint, user_settings CRUD)
- 2026-03-14: Completed 00-04 (backup.sh + restore.sh; human checkpoint approved)
- 2026-03-14: Phase 00-infrastructure COMPLETE — verified 10/11 requirements
- 2026-03-16: Completed 01-03 (artwork fetch pipeline)
- 2026-03-16: Completed 01-04 (Playwright screenshot pipeline)
- 2026-03-16: Completed 01-05 (E2E smoke test + human verification — all 28 TRKL requirements verified)
- 2026-03-20: Inserted Phase 1.5 (Design System Foundation) — Tailwind CSS + shadcn-vue + Cyberpunk HUD design language, Pinia state management, component decomposition
- 2026-03-20: Completed 1.5-01 (Tailwind v4 + Cyberpunk HUD design tokens + variable fonts + all mockup-derived utilities)
- 2026-03-20: Completed 1.5-03 (Pinia stores: settings, tracklist, ui + design-tokens.ts with 5 presets — 30 tests GREEN)
- 2026-03-20: Completed 1.5-04 (TrackcardPreview.vue decomposed into 6 sub-components + TrackcardPreviewPanel.vue — 464→60 lines)
- 2026-03-22: Completed 02-07 (Human verification checkpoint — backend 21s green, frontend 109 tests green, all 17 SOCL requirements verified)
- 2026-03-22: Phase 02-social-media-scheduler COMPLETE — all plans 01-07 executed and human-verified
- 2026-03-22: Phase 1.5-design-system-foundation COMPLETE — design system, mockup patterns, Pinia stores, component decomposition, singleton components, responsive mobile shell, light/dark theme
- 2026-03-22: Completed 03-01 (EPK data layer — migration 004, EPKContent/EPKExport models, repository with 5 methods, 10 unit tests GREEN)
- 2026-03-22: Completed 03-02 (EPK service layer + PDF generator + HTTP handler — 8 methods, renderEPKPDF+renderMarkdown, 8 routes at /api/v1/epk, 29 tests GREEN)
- 2026-03-23: Phase 03-epk-press-kit-builder COMPLETE — all 7 plans executed and human-verified
- 2026-04-27: Phase 1.5.5 Kinetic HUD UI migration COMPLETE — full pixel-perfect redesign; new gigs/finance pages; mock data layer; proxy conditional on env var
- 2026-04-27: Documentation review and update — CLAUDE.md rewritten (was duplicate of AGENTS.md); README.md refreshed; STATE.md progress counters updated (7 completed phases)
- 2026-04-27: Added Phase 0.5 (Garage S3 Storage) — inserted between Phase 0 and Phase 1 to replace MinIO with Garage (open-source, actively maintained S3 server); updated ROADMAP.md with phase entry and progress table; README.md gains mock vs backend status table and Garage compatibility table
- 2026-11-24: Planning docs synced with shipped code — 4.9 RA marked complete, 4.10 merged (PR #49), Phase 9 checked off, 4.8 checklist renamed to Spotify, stale 4.5 "in progress" heading and footer fixed, promoter P3 status noted

---

_Phase: 7-tour-manager_
_Status: NOT STARTED — discuss/plan next_

## Mock vs Backend Implementation Audit

During documentation review (2026-04-27), each page and feature was audited against the actual codebase. Findings:

### Pages — Mock vs Backend

| Page | UI Status | Mock Data | Backend |
|---|---|---|---|
| `/` Dashboard | ✅ Complete | Static (no API) | — Phase 8 wiring |
| `/tracklist` | ✅ Complete | GET /api/v1/tracklists | ✅ Full CRUD + generate |
| `/social` | ✅ Complete | GET social/posts + accounts | ✅ Full CRUD + publish + worker |
| `/epk` | ✅ Complete | GET/PUT /api/v1/epk/content | ✅ Full CRUD + photos + PDF |
| `/gigs` | ⚠️ Mock UI | Static (hardcoded) | — Phase 4 |
| `/finance` | ⚠️ Mock UI | Static (hardcoded) | — Phase 5 |

### Go Backend — Per Package

| Package | Handler | Service | Repository | Migration |
|---|---|---|---|---|
| platform/health | ✅ | — | — | — |
| platform/storage | ✅ | — | ✅ | — |
| platform/crypto | ✅ | — | — | AES-256-GCM token encryption |
| settings | ✅ GET/PUT | ✅ | ✅ | 001 |
| tracklist | ✅ CRUD+generate | ✅ | ✅ | 002 |
| social | ✅ CRUD+retry | ✅ | ✅ | 003 |
| social/worker | ✅ publish | ✅ | ✅ | 003 |
| social/instagram | ✅ OAuth | ✅ | ✅ | 003 |
| epk | ✅ CRUD | ✅ | ✅ | 004 |
| epk/pdf | ✅ | ✅ | — | 004 |
| artwork | — (workers only) | ✅ | ✅ | — (no migration) |
| gig | — | — | — | — (Phase 4) |
| finance | — | — | — | — (Phase 5) |

### Mock Handlers at apps/dj/server/api/v1/

| Endpoint | Mock File |
|---|---|
| GET /api/v1/settings | settings.get.ts |
| GET /api/v1/tracklists | tracklists/index.get.ts |
| GET /api/v1/tracklists/:id | tracklists/[id].get.ts |
| GET /api/v1/social/posts | social/posts.get.ts |
| POST /api/v1/social/posts | social/posts.post.ts |
| GET /api/v1/social/accounts | social/accounts.get.ts |
| GET /api/v1/epk/content | epk/content.get.ts |
| PUT /api/v1/epk/content | epk/content.put.ts |
