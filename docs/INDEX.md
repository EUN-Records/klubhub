# Documentation index

KlubHub DJ is a self-hosted career-management platform for independent DJs.
The docs in this folder are organised by audience. Start with the doc that
matches your role.

## Self-hosters — "how do I run this in production?"

| Doc | Why read it |
|-----|-------------|
| [`SELF-HOSTING.md`](./SELF-HOSTING.md) | End-to-end local install with the production compose file, reverse-proxy examples (Caddy / nginx), backup schedule, restore runbook, upgrade procedure |
| [`DOOR.md`](./DOOR.md) | For promoters: set up door phones with a code, install the door app, PINs, and what to do with a lost phone |
| [`PRODUCTION.md`](./PRODUCTION.md) | Operator runbook focused on agents (verify, upgrade, rotate, troubleshoot) with a short "For humans" section for the small set of decisions only a human can make |
| [`CONFIGURATION.md`](./CONFIGURATION.md) | Every env var, type, default, and example. Required vs. optional. |
| [`EDITIONS.md`](./EDITIONS.md) | Open-source, licensed, and SaaS editions; which features are licensed and the flags that switch them on (e.g. Resident Advisor import) |
| [`container-images.md`](./container-images.md) | GHCR image tags for both products, how to verify a published manifest, and the current default-tag caveats |
| [`OPERATIONS.md`](./OPERATIONS.md) | Day-to-day operations: health, log shipping, updating, key rotation, restore drills, container resource limits |
| [`INVOICING.md`](./INVOICING.md) | The invoicing contract: JSON shapes, endpoints, VAT rules, e-invoice export, document archive, extension points (Phase 5) |
| [`../CHANGELOG.md`](../CHANGELOG.md) | Release history and what's changed since the last tagged release |
|| [`release-notes/v1.0.1.md`](./release-notes/v1.0.1.md) | Runtime, CI, and onboarding hardening (PRs #5, #7, #9, #10, #11, #12); operator follow-up steps for GHCR publish and Plunk workflow rename |
|| [`release-notes/v1.1.0-phase5.md`](./release-notes/v1.1.0-phase5.md) | **Phase 5** — Finance Tracker module: invoices, payments, agreements, PDF rendering, self-hostable Plunk email |
| [`release-notes/v1.6.1.md`](./release-notes/v1.6.1.md) | **v1.6.1** — fixes for receipt uploads and booking requests; roll back to v1.6.0 only |
| [`release-notes/v1.6.0.md`](./release-notes/v1.6.0.md) | **v1.6.0** — edit and delete releases, Promoter demo in the browser, groundwork for several DJs per install; upgrade from v1.4.0 or later |
| [`release-notes/v1.5.2.md`](./release-notes/v1.5.2.md) | **v1.5.2** — security fixes, and two things to do by hand |
| [`release-notes/v1.5.1.md`](./release-notes/v1.5.1.md) | **v1.5.1** — starts on Linux when installed as root or any user other than uid 1000 |
| [`release-notes/v1.5.0.md`](./release-notes/v1.5.0.md) | **v1.5.0** — reliability and privacy fixes, e-invoices on ARM, replaceable calendar links, Promoter door by QR code (preview); upgrade from v1.4.0 |
| [`release-notes/v1.4.0.md`](./release-notes/v1.4.0.md) | **v1.4.0** — Release Planner, Promoter campaign email (preview), images at `ghcr.io/eun-records`, groundwork for several DJs per install; upgrade steps |
| [`release-notes/v1.3.1.md`](./release-notes/v1.3.1.md) | **v1.3.1** — v1.3.0 plus base-image security fixes (libpam, libzstd); the first published 1.3 image |
| [`release-notes/v1.3.0.md`](./release-notes/v1.3.0.md) | **v1.3.0** — availability and booking outreach (sends gated), safe installer updates with backup and rollback, amd64 images, Promoter image preview; upgrade steps |
| [`release-notes/v1.2.0.md`](./release-notes/v1.2.0.md) | **v1.2.0** — e-invoicing (Factur-X / XRechnung), document archive, receipts, Rider Templates, tracklist editor, Host allowlist; upgrade steps |
| [`../SECURITY.md`](../SECURITY.md) | Threat model, supported versions, vulnerability reporting — including [KlubHub Promoter's security model](../SECURITY.md#klubhub-promoter-security-model) |
| [`../.env.example`](../.env.example) | Annotated template for the env vars |

**KlubHub Promoter self-hosters:** start with [`SELF-HOSTING.md`'s Promoter section](./SELF-HOSTING.md#klubhub-promoter--self-hosting-preview) — a separate Compose project, own database, and no public surface (admin-only, private tool; see `.claude/plans/promoter-app.plan.md` §12).

## Visitors — "what is this?"

| Doc | Why read it |
|-----|-------------|
| [`../README.md`](../README.md) | Feature overview, quick-start, environment variables, project structure |
| [`DEMO.md`](./DEMO.md) | The browser-only demos of [KlubHub DJ](https://klubhub.io/demo/) and [Promoter](https://klubhub.io/demo/promoter/): how they work, what is simulated, how to build and preview them |
| [`v1-release-plan.md`](./v1-release-plan.md) | The roadmap to v1.0.0 — what modules ship, what is gated behind the future cloud product |
| [`v2-saas-migration-plan.md`](./v2-saas-migration-plan.md) | Future SaaS evolution (KlubHub Cloud) and how it relates to the open-source build |

## Contributors — "how do I build / extend this?"

| Doc | Why read it |
|-----|-------------|
| [`../CONTRIBUTING.md`](../CONTRIBUTING.md) | Dev setup, code conventions, PR workflow, how to add a new module |
| | [`../AGENTS.md`](../AGENTS.md) | Nx-specific guidance (always run tasks through `pnpm nx …`) |
| | [`../CLAUDE.md`](../CLAUDE.md) | Conventions specifically for Claude / AI coding assistants |
| [`ARCHITECTURE.md`](./ARCHITECTURE.md) | System architecture: services, module boundaries, data flow, deployment topology |
| [`../DESIGN.md`](../DESIGN.md) | The Kinetic HUD design system: tokens, typography, spacing, components — extracted from `libs/ui` |
| [`github-pages.md`](./github-pages.md) | The klubhub.io static site: local preview, deployment, DNS |
| [`../scripts/backup.sh`](../scripts/backup.sh) / [`../scripts/restore.sh`](../scripts/restore.sh) | Database + storage backup / restore (Postgres + Garage S3) |

## Maintainers / spec authors

| Doc | Why read it |
|-----|-------------|
| [`KlubHub_DJ_BRD_v2.0_Platform.md`](./KlubHub_DJ_BRD_v2.0_Platform.md) | Business Requirements Document — product vision, scope, personas |
| [`KlubHub_DJ_BRD_v2.0_Addendum.md`](./KlubHub_DJ_BRD_v2.0_Addendum.md) | Addendum to the BRD (clarifications, scope refinements) |
| [`KlubHub_DJ_NFR_v1.0.md`](./KlubHub_DJ_NFR_v1.0.md) | Non-Functional Requirements — performance, security, reliability targets |

## Screenshots

UI screenshots live in [`screenshots/`](./screenshots/). See
[`screenshots/README.md`](./screenshots/README.md) for the naming convention
when adding new images.
