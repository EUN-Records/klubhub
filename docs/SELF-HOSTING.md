# KlubHub DJ — Setup and Self-Hosting

This is the canonical setup guide for frontend mocks, a local development backend, and an image-only production deployment. Run commands from the repository root. Keep the scripts, Compose files, and image version from a compatible release together; downloading only a Compose file is not enough.

> **Release status:** `docker-compose.prod.yml` defaults `IMAGE_TAG` to `v1.5.0`, published for `linux/amd64` and `linux/arm64` when the tag was pushed (see [container images](./container-images.md) and the [v1.5.0 release notes](./release-notes/v1.5.0.md)). Do not fall back to `1.0.1`: it predates invoicing, e-invoices and rider templates. `bash scripts/setup.sh prod` does not set `IMAGE_TAG` itself.

## One-line install

For a production install on one machine, the installer does everything below for you: DJ, Promoter, or both.

```bash
curl -fsSL https://klubhub.io/install.sh | bash
```

`klubhub.io/install.sh` is this repository's `scripts/install.sh`, published by the site build; `https://raw.githubusercontent.com/EUN-Records/klubhub/main/scripts/install.sh` serves the same file. It checks Docker (Compose v2), git, curl, openssl and python3 plus free ports; fetches this repository at one commit into `~/klubhub` and uses the newest images CI built from that commit or its history (images are only rebuilt when a product's files change); creates all secrets (never overwriting existing ones); starts the stack(s); and for Promoter creates the NATS credentials (`nsc` runs in a container), the encryption key and your organisation, printing a one-time owner sign-up link. Everything stays on `127.0.0.1` unless you choose otherwise.

Non-interactive examples:

```bash
# Promoter only, no questions
curl -fsSL …/install.sh | bash -s -- --promoter --yes \
  --org-name "My Collective" --owner-email me@example.com --owner-name "Me"

# Both, behind a reverse proxy on your own domains
curl -fsSL …/install.sh | bash -s -- --both --yes \
  --dj-url https://dj.example.com --s3-url https://files.example.com \
  --origin https://promoter.example.com --owner-email me@example.com
```

| Option | Default | Meaning |
|---|---|---|
| `--dj`, `--promoter`, `--both` | ask | Products to install |
| `--dir DIR` | `~/klubhub` | Install directory |
| `--name NAME` | none | Name this install so several can run on one machine, each with its own Compose projects and volumes (give each its own ports too). Set it on the first install; it is kept and cannot be changed. |
| `--ref REF` | `main` | Branch, tag or commit; images default to the newest `sha-<commit>` build in its history (`--dj-tag`, `--promoter-tag` override) |
| `--check` | off | Check the machine and show the commit, images and ports that would be used; starts nothing |
| `--bind ADDR` | `127.0.0.1` | Host address to publish on (`0.0.0.0` only behind a firewall or VPN) |
| `--dj-port`, `--s3-port`, `--promoter-port` | 8080, 39000, 8090 | Published ports |
| `--dj-url`, `--s3-url`, `--origin` | local URLs | Browser-facing URLs (CORS, presigned storage links, Promoter origin) |
| `--no-ra-import`, `--log-level LEVEL` | RA import on, `info` | Feature and logging switches |
| `--dj-env KEY=VALUE`, `--promoter-env KEY=VALUE` | — | Any other Compose variable (repeatable), e.g. `SPOTIFY_CLIENT_ID=…` |
| `--org-name`, `--slug`, `--owner-email`, `--owner-name`, `--timezone`, `--currency` | ask | Promoter organisation and first owner |
| `--emulate-arm64` | off | On x86, run an arm64-only DJ tag (`v1.2.0` and earlier) through QEMU (slow); `v1.3.1` and later run natively |
| `-y`, `--yes` | off | Accept defaults, never prompt |

Every option can also be given as `KLUBHUB_<OPTION>` in the environment. Settings are saved privately in `~/klubhub/.local/` and reused on every re-run. Afterwards use `~/klubhub/klubhub`:

```bash
~/klubhub/klubhub status            # containers and ports
~/klubhub/klubhub logs promoter     # follow logs (dj | promoter)
~/klubhub/klubhub config            # saved settings (secrets masked)
~/klubhub/klubhub set dj LOG_LEVEL=debug   # change a setting and apply it
~/klubhub/klubhub update            # newest main (or: update <ref>)
~/klubhub/klubhub update --release  # newest final v* tag (skips -rc)
~/klubhub/klubhub update v1.3.0-rc.1   # install a candidate/specific tag (positional ref, not --ref)
~/klubhub/klubhub backup            # snapshot data + secrets to .local/backups/
~/klubhub/klubhub rollback          # restore the previous version (one step back)
~/klubhub/klubhub backup-info       # what to back up
```

KlubHub DJ tags up to `v1.2.0` are arm64-only; `v1.3.1` and later also ship `linux/amd64` (see System requirements). On x86 the installer runs `v1.3.1` and later natively (it sets `APP_PLATFORM=linux/amd64`) and uses arm64 emulation only for older tags. The rest of this guide explains each step for manual setups and operations.

## System requirements

- Use Docker Engine 24+ with Compose v2 and a running daemon. On Apple Silicon, Docker Desktop or OrbStack provides the Linux VM.
- Production app images target `linux/amd64` and `linux/arm64` from `v1.3.1`; earlier published tags are `linux/arm64` only. On x86 set `APP_PLATFORM=linux/amd64` with such a tag.
- Local frontend development needs Node and pnpm matching the repository toolchain; run `pnpm install` first.
- Setup uses Bash, Python 3, and Docker Compose. Reserve space for PostgreSQL, Garage objects, browser dependencies, and backups.

The app is single-user and network-private, **not an authenticated public SaaS**. TLS encrypts traffic; CORS controls browser cross-origin access. Neither authenticates a user. Keep the stack private or place it behind an authentication gateway before making it accessible from untrusted networks.

## Frontend-only mock mode

Leave `NUXT_PUBLIC_API_BASE` unset in both your shell and any local environment overrides. No Docker services are needed.

```bash
pnpm install
pnpm nx serve @dev/dj
```

Open http://localhost:4200. Nitro serves the mock handlers under `apps/dj/server/api/v1/`.

## Development with a real backend

Setup creates private file secrets and a Garage configuration under `.local/dev`, bootstraps the Garage layout, bucket, and application key, and starts the default `docker-compose.yml` stack. It preserves existing credentials on reruns; it is not a reset or rotation command.

```bash
bash scripts/setup.sh dev
```

Omitting the mode also selects `dev`. The Docker stack contains `db`, `storage`, and a locally built API only. Run Nuxt on the host in a second terminal:

```bash
NUXT_PUBLIC_API_BASE=http://127.0.0.1:8080 pnpm nx serve @dev/dj --host 0.0.0.0 --port 4200
```

Open http://localhost:4200. The API health endpoint is http://127.0.0.1:8080/api/v1/health. The API container listens on `0.0.0.0:8080`, while Docker publishes it on host loopback by default. These are different bind addresses: binding the API to loopback *inside* the container prevents Docker forwarding from reaching it.

The API's rendering callback uses `NUXT_INTERNAL_URL=http://host.docker.internal:4200`. Nuxt must listen on the host interface reachable from Docker, which is why the command uses `--host 0.0.0.0`. Restrict that development server with your firewall and use a trusted network. If rendering fails, check host-name resolution from Docker, host firewall rules, and whether Nuxt is still running.

### Optional Garage administration

The development override publishes Garage's admin endpoint on host loopback. It is optional, not a frontend container or a production override. After setup, apply it with:

```bash
docker compose --env-file /dev/null -f docker-compose.yml -f docker-compose.dev.yml up -d
```

Garage admin uses container port `3903`; S3 uses container port `3900`. Do not confuse either with the RPC port `3901`, and do not expose admin or RPC to untrusted networks. The setup script handles provisioning without asking you to print keys or evaluate shell output.

### Optional self-hosted email (Plunk)

Transactional email (invoices issued/paid/cancelled, agreement sent/signed) is delivered through [Plunk](https://github.com/useplunk/plunk), an open-source email platform built on AWS SES. The compose stack supports **both** options without modifying the base services:

| Mode | Command | Email delivery |
|---|---|---|
| Hosted Plunk | (no overlay) | Outbound to `https://app.useplunk.com`; requires `PLUNK_API_KEY` env var |
| Self-hosted Plunk | overlay below | Outbound to your cluster's SMTP relay (default: AWS SES); no third-party account required |

For the **stand-alone product** specifically, self-host Plunk so email data never leaves the host's infrastructure. Bootstrap:

```bash
# Generate secrets/email.env + secrets/plunk_api_key (both gitignored) and
# start the plunk service alongside the rest of the stack under the
# `email` profile.
bash scripts/plunk-bootstrap.sh
docker compose \
  --env-file /dev/null \
  -f docker-compose.yml \
  -f docker-compose.email.yml \
  --profile email \
  up -d
```

After the first start, open http://localhost:3030 in a browser, create the admin account, copy the project ID into `secrets/email.env`, and paste the project API key into `secrets/plunk_api_key` (single value, no other content — it is mounted verbatim as the `plunk_api_key` Docker secret). Restart the API so the new env vars and secret take effect:

```bash
docker compose --env-file /dev/null \
  -f docker-compose.yml -f docker-compose.email.yml --profile email \
  restart app
```

The same overlay applies to `docker-compose.prod.yml`; substitute it for `docker-compose.yml` in the commands above. `secrets/email.env` and `secrets/plunk_api_key` are **not** committed and are the only places these secrets live outside of the standard `secrets/dev/` tree. `secrets/plunk_api_key` is mounted on the `app` service as the `plunk_api_key` Docker secret at `/run/secrets/plunk_api_key` — a Compose secret always mounts as a single file at `/run/secrets/<name>`, never a directory, so this is a dedicated file rather than a value inside `email.env`. Override its location with `PLUNK_API_KEY_SECRET_FILE` if you manage secrets elsewhere; `PLUNK_API_KEY_FILE` on the `app` service is kept in sync with the same default.

**Wiring at runtime:**

- `PLUNK_BASE_URL` → either `https://app.useplunk.com` (hosted) or `http://plunk:3000` (self-hosted, default in the overlay)
- `PLUNK_PROJECT_ID` → Plunk project UUID
- `PLUNK_API_KEY_FILE` → path to a file containing the project API token (Bearer); defaults to `/run/secrets/plunk_api_key`, backed by `secrets/plunk_api_key` on the host
- `PLUNK_FROM_EMAIL` / `PLUNK_FROM_NAME` → default sender for transactional messages

If any of these are missing at boot, the API still mounts `/api/v1/finance/emails/*` but queues messages without sending them — the outbox row is preserved for replay once Plunk is reachable.

The same Plunk configuration powers DJ→promoter outreach (`/api/v1/outreach/*`): booking-request emails with the EPK PDF attached. The API still mounts the outreach routes when Plunk is missing, but `POST /api/v1/outreach/requests` answers 503. Optional knobs: `OUTREACH_FROM_NAME` (From display name, defaults to `PLUNK_FROM_NAME`), `OUTREACH_MAX_PER_DAY` (per-day send cap, default 50, failed attempts count), `EPK_PUBLIC_URL` (fills the `{{epk_link}}` template variable). The OSS DJ API is unauthenticated — put `/api/v1/outreach/*` behind your reverse-proxy authentication, as with the finance email endpoints; the per-day cap bounds the damage.

## Production

Use `docker-compose.prod.yml` **alone**, not merged with the development files. It contains only image references, with no local application build:

| Service | Image | Role |
|---|---|---|
| `db` | `postgres:16-alpine` | PostgreSQL; no published host port. |
| `storage` | `dxflrs/garage:v2.2.0` | Garage S3; loopback host port 39000 by default. |
| `app` | `ghcr.io/eun-records/klubhub-dj-api:${IMAGE_TAG:-v1.5.0}` | One supervised Go + Nuxt/Node + Playwright app container. |

To run a build newer than the default release, export `IMAGE_TAG` to its `sha-<commit>` tag from [container images](./container-images.md) before setup.

```bash
# Set IMAGE_TAG to the published version you intend to run, then:
bash scripts/setup.sh prod
```

Setup uses `.local/prod` for private secrets and Garage configuration, provisions storage, and starts the stack. `SERVE_FRONTEND=true` belongs only to production. Go handles API requests and proxies UI/rendering requests to the Node runtime. Nuxt listens internally on port 3000, which is not published. Open http://127.0.0.1:8080 for the UI and use the same port for the API.

Check the deployment rather than assuming startup means readiness:

```bash
docker compose --env-file /dev/null -f docker-compose.prod.yml ps
curl --fail http://127.0.0.1:8080/api/v1/health
curl --fail --output /dev/null http://127.0.0.1:8080/
```

Also test a real upload, a browser-visible stored image, and a generated tracklist image. An API health response alone does not prove that the UI or Playwright rendering works.

## Configuration and remote browsers

The gitignored `.local/dev` and `.local/prod` directories are separate private state. Keep them backed up securely with their matching data. Do not delete them to troubleshoot an existing database: regenerated credentials will not match persisted data. Do not commit or paste their contents into issues.

See [Configuration](./CONFIGURATION.md) for overrides. Setup does not load a root `.env` file; pass overrides as exported environment variables. Preserve those same values in subsequent commands. The Compose examples use `--env-file /dev/null` to avoid silently importing an unrelated root `.env`.

- `BIND_ADDRESS` controls the host-published app/API interface and defaults to loopback. It does not change the API's all-interface container listener.
- `S3_BIND` independently controls the host-published S3 interface and defaults to loopback. Changing the app bind does not expose S3.
- `S3_PUBLIC_ENDPOINT` is the URL embedded in presigned links. Its default `http://127.0.0.1:39000` works only for a browser on the Docker host. A remote browser needs an explicitly configured, reachable S3 URL; container DNS names and the server's loopback address will not work.
- For HTTPS pages, use an HTTPS S3 endpoint too, to avoid mixed-content failures. Preserve the signed host/path when proxying S3.
- Set `CORS_ORIGIN` for the actual frontend origin when changing the scheme, hostname, or port. CORS is not authentication.

A host reverse proxy forwards production UI and API traffic to **one upstream**, `127.0.0.1:8080`. Add authentication at that boundary and keep the backend loopback-bound. A proxy running in another container needs a deliberately configured Docker-network upstream; its own loopback is not the app container. S3 needs its own reachable route for browser downloads. Do not forward the internal Nuxt port or Garage administration ports.

## Phone access

Taking a receipt photo, or using the app on a phone at all, means the phone has to reach the server. By default nothing is published beyond `127.0.0.1`, and the app has **no login**, so do not just bind it to your Wi-Fi.

- **The camera works over plain HTTP.** The "Take photo" button is a file input with `capture`, which hands off to the phone's own camera app; it needs neither HTTPS nor a permission prompt. What does need a secure context (HTTPS or `localhost`) is a live camera preview inside the page and installing the app as a PWA; KlubHub uses neither.
- **Preferred: a private network such as [Tailscale](https://tailscale.com).** Put the server and the phone on the same tailnet and open the server's tailnet address (`tailscale serve` can give it HTTPS). Nothing is exposed to the internet and there is nothing to authenticate.
- **Or a reverse proxy with authentication** (Caddy, nginx) on your own domain, forwarding only to `127.0.0.1:8080` (see above). Set `CORS_ORIGIN` to the public origin.
- **Home Wi-Fi only:** set `BIND_ADDRESS=0.0.0.0` only behind a firewall on a network you trust. Never on shared or public Wi-Fi.
- **Uploads go through the API**, not straight to S3, so the phone only needs to reach the app port. `S3_PUBLIC_ENDPOINT` matters only for presigned downloads elsewhere in the app.
- **No phone at all:** on a laptop, drag and drop or the file picker work the same, so a scanner's output folder or AirDropped photos are fine.

## E-invoices (Factur-X, XRechnung)

Both Compose files run an `einvoice` service (`gflohr/e-invoice-eu`, pinned by digest) that builds the structured invoice files, and set `EINVOICE_URL=http://einvoice:3000` on the app. It has **no authentication**, so it publishes no port and sits on the internal Compose network only; never add a `ports:` entry for it. The image runs natively on amd64 and arm64. Every export is checked against the EN 16931 and XRechnung rules by KlubHub's own rule engine before it is returned (not the official KoSIT validator that public-sector portals use; CI runs KoSIT over the generated files). To turn export off, unset `EINVOICE_URL` (the invoice sheet then says it is not enabled). See [INVOICING.md](./INVOICING.md#43-e-invoice-export).

## Upgrades and existing installations

Development and production use different Compose project names and project-scoped volumes, without fixed container names. This isolates data and credentials, but does not avoid host-port collisions. Stop the other mode first or configure different published ports and matching callback/browser URLs.

**The previous `klubhub-dj` project does not automatically migrate.** Starting the new production project can create empty volumes while leaving old data untouched. Do not treat that as a successful upgrade.

1. Record the existing project name, volume names, image tag, configuration paths, and credentials. Inspect container mounts and volume metadata without printing secret contents.
2. Back up PostgreSQL, Garage, and the matching private configuration. Verify the backup with an isolated restore drill.
3. Stop the old writers. Choose explicit reuse of the old volumes through a reviewed Compose override, or migrate/restore into the new project. Preserve the matching database and Garage credentials and token encryption key; do not generate replacements for old data.
4. Check the resolved volume mounts and project name before starting the replacement. Never run two database containers against the same PostgreSQL volume.
5. Select a published compatible image, then start the chosen deployment. Verify health, existing records, stored objects, and rendering before removing any old resources.

For later upgrades within the same project, `./klubhub update` (or `update --release` to pin to the newest `v*` tag) backs up the databases, Garage storage and secrets to `.local/backups/<timestamp>/` first, then rolls the containers to the new images and records the previous version. If a service does not become healthy after the update, the installer says so and points at `./klubhub rollback`, which restores the previous image tags and commit (one step back). Database migrations may make an image-only rollback unsafe; in that case also restore the matching backup from `.local/backups/`. Run `./klubhub backup` any time for a manual snapshot, and keep an offline copy of the secrets folders as `backup-info` describes. For the day-to-day update procedure and guidelines, see [Operations](./OPERATIONS.md#updating).

`docker compose down` normally preserves named volumes. **`down -v` deletes them. Use it only for disposable data, never as an upgrade or routine troubleshooting step.** Do not remove the old project or its volumes until migration is verified.

## Operations and security

See [Operations](./OPERATIONS.md) for health, logs, backup prerequisites, and rotation. Report security issues through [SECURITY.md](../SECURITY.md).

---

# KlubHub Promoter — self-hosting (preview)

KlubHub Promoter runs as its own Compose project (`klubhub-promoter`) with its
own database, NATS server and volumes. It never shares data with KlubHub DJ.
Self-hosted Promoter is a **private** tool: the UI is published on
`127.0.0.1:8090` only. Reach it over a VPN such as Tailscale or a reverse
proxy you control; door phones need that same network. Public event pages,
RSVP and submission links are a SaaS feature (see
`.claude/plans/promoter-app.plan.md` §12).

Requirements: Docker with Compose v2, `openssl`, and
[`nsc`](https://github.com/nats-io/nsc) (`brew install nsc`) to create the
NATS credentials.

No versioned Promoter release exists yet — only `sha-<commit>` tags are
published to `ghcr.io/eun-records/klubhub-promoter-api`. The first `v*` release
tag pushed to the repository will also publish `:vX.Y.Z` for the Promoter. `PROMOTER_TAG` has no
default, so `docker compose` refuses to start until you set it: pick the
newest tag from a [package listing](https://github.com/EUN-Records/klubhub/pkgs/container/klubhub-promoter-api)
(the one-line installer does this resolution for you).

```bash
# 1. Secrets and NATS credentials (created once, never overwritten)
scripts/promoter-secrets.sh

# 2. Back up the key-encryption key OFFLINE before storing any data
#    .local/promoter/secrets/kek and .local/promoter/secrets/kek_id

# 3. Start the stack (migrations run automatically)
export PROMOTER_TAG=sha-<commit>   # newest published tag; see above
docker compose -f docker-compose.promoter.yml up -d

# 4. Create your organisation and first owner, then open the printed link
docker compose -f docker-compose.promoter.yml run --rm --entrypoint /promoter promoter bootstrap \
  --org-name "My Collective" --slug my-collective \
  --timezone Europe/Berlin --currency EUR \
  --owner-email you@example.com --owner-name "Your Name"
```

After signing in, open **Account security** and add an authenticator app.
Owners, admins and finance need it to manage members, security and money.

Set `PROMOTER_PUBLIC_ORIGIN` to the exact URL you use in the browser (for
example `https://promoter.tailnet.example`); requests from any other origin
are refused.

Optional: with Infisical, wrap commands in `scripts/with-secrets.sh`.

**Frontend-only development** (mock API): `pnpm nx serve @dev/promoter`
(port 4400). **Backend development**: start `promoter-db` and
`promoter-nats` from the compose file, run `promoter migrate`, then
`pnpm nx serve @dev/promoter` with
`NUXT_PUBLIC_API_BASE=http://127.0.0.1:8081`.

Security model, key custody and KEK rotation: [SECURITY.md](../SECURITY.md#klubhub-promoter-security-model).
