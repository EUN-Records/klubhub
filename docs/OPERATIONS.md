# KlubHub DJ — Operations

Use [Setup and Self-Hosting](./SELF-HOSTING.md) for first startup. Updating an existing install is covered in [Updating](#updating) below. The examples below target production with `docker-compose.prod.yml` alone. For development, select `docker-compose.yml` instead. Preserve the same project name, private-state paths, image tag, and environment overrides used at setup.

## Health and logs

Check the services and both app endpoints:

```bash
docker compose --env-file /dev/null -f docker-compose.prod.yml ps
curl --fail http://127.0.0.1:8080/api/v1/health
curl --fail --output /dev/null http://127.0.0.1:8080/
docker compose --env-file /dev/null -f docker-compose.prod.yml logs --tail=100 api
```

The production `api` service contains supervised Go and Nuxt/Node processes plus Playwright. UI and API share port 8080; internal Nuxt port 3000 is not published. A passing API probe is not sufficient evidence that the frontend or image renderer works: exercise an upload, a stored-image download from the actual browser, and image generation too.

The Go API emits structured logs via `rs/zerolog`. `LOG_LEVEL` defaults to `info`. Treat logs as sensitive: inspect and redact them before sharing, especially integration errors and URLs carrying access credentials. Use Compose service names rather than hard-coded container names.

Check Garage independently when investigating storage failures:

```bash
docker compose --env-file /dev/null -f docker-compose.prod.yml exec -T storage /garage status
```

An unauthenticated S3 request is not a reliable liveness probe. For failed browser downloads, check `S3_PUBLIC_ENDPOINT` and the independent `S3_BIND` setting. A remote browser cannot use the server's loopback URL.

## Backup and restore

Back up PostgreSQL and Garage together, and securely preserve the matching mode-specific private configuration, token encryption key, and Garage credentials. Record the Compose project, volume names, and image tag. A data archive alone is not a complete recovery plan.

The current backup/restore scripts accept `-f` for the Compose file. Do not assume they accept `-p`; use `COMPOSE_PROJECT_NAME` when an explicit project override is required. Inspect their help for the checkout you deploy:

```bash
bash scripts/backup.sh --help
bash scripts/restore.sh --help
```

The scripts require the AWS CLI and S3 credentials supplied through their documented environment. Setup's private file secrets are not automatically exported into the invoking shell. Arrange secure environment injection without printing credentials or placing them in command-line arguments, and set the S3 endpoint reachable from the backup host. Keep production and development credentials separate.

Once those prerequisites are satisfied, select the production file explicitly:

```bash
bash scripts/backup.sh -f docker-compose.prod.yml /var/backups/klubhub
```

Verify that the archive exists and contains the expected database dump and object files. Schedule backups only after a manual backup and an isolated restore drill succeed. Do not use production as the restore-drill target.

**Restore is destructive:** it drops and recreates the target database and copies stored objects. Stop writers and verify the target project, credentials, volumes, and archive before invoking it. Validation does not make a later failure safe or guarantee that the original database survives. Use an exact archive path, not a wildcard that might select multiple backups.

Follow the script's help for restore syntax, and run it first against isolated disposable volumes with noncolliding host ports. Verify records, object downloads, and rendering afterward. Document the actual result; do not label an unexecuted drill as successful.

### Keep guest names out of backups

Erasing an event clears the live Promoter database only. Backups made before that still hold the names, together with the key that opens them. If a leaked backup would put your guests at risk, leave them out:

```bash
./klubhub set promoter PROMOTER_BACKUP_GUESTS=false
```

From then on, `./klubhub backup` and the backup before each update leave out guests, tickets and orders, check-ins, artists' guest allocations, door PINs, and sent emails and offers. Events, line-ups, venues, team accounts, finances, saved contacts and the ban list (which stays end-to-end encrypted) are still included.

- **Restoring such a backup loses the guest lists.** If the server fails before a party, they have to be entered again. Avoid updating between filling a list and the end of the event.
- Promoter must be running. The raw copy used for a stopped database would include every name, so the backup is refused; run `./klubhub start` first.
- **Delete older backups yourself**, including copies elsewhere. The backup lists the ones on this server that can still hold names.
- Snapshots of the whole server or its disk, made by your hosting provider for example, still include everything.

Set it back to `true` to include guests again.

## Updating

Updates go through the installer, never through a second stack or a manual image swap. From the install directory (default `~/klubhub`):

```bash
./klubhub update              # newest commit on the saved ref (usually main)
./klubhub update --release    # newest v* release tag
./klubhub update <ref>        # a specific branch, tag or commit
```

What an update does, in order:

1. **Backs up first.** Databases (logical `pg_dump` while the stack is up, raw volume copy when it is stopped), Garage storage and the secrets/settings files are copied to `.local/backups/<timestamp>/`. A failed dump aborts the update — it never updates without a backup. With [`PROMOTER_BACKUP_GUESTS=false`](#keep-guest-names-out-of-backups) guest lists are left out, and a stopped Promoter is refused.
2. **Rolls the containers** to the newest published image for the selected ref and waits for both health endpoints.
3. **Records the previous version** (ref, commit, image tags) in `.local/installer.env` as `KLUBHUB_PREV_*`.
4. **Prunes dangling images.** Previous release tags are kept, so rollback stays possible.

If a service does not become healthy after the update, the installer prints the rollback instructions and exits non-zero. Roll back one step with:

```bash
./klubhub rollback            # reinstalls the previous ref, commit and image tags
```

Database migrations may make an image-only rollback unsafe: if the update ran migrations, also restore the matching backup from `.local/backups/` (see [Backup and restore](#backup-and-restore)). `./klubhub backup` takes a manual snapshot at any time; `./klubhub backup-info` lists what else to keep offline.

Guidelines:

- Check free disk space before updating: the backup plus the new images need room (see [Persistent storage and resource monitoring](#persistent-storage-and-resource-monitoring)).
- Verify health after the update (see [Health and logs](#health-and-logs)); a green `/api/v1/health` is necessary, not sufficient — exercise an upload and a stored-image download.
- Keep the pre-update backup until the new version is confirmed good; delete old backups only after that.
- Never `docker compose down -v` as part of an update (see [Stop and start](#stop-and-start)).

## Secret rotation

Setup is idempotent provisioning, not a rotation tool. Deleting `.local/prod` and rerunning setup can replace credentials while leaving a database and Garage volume that still expect the old values.

Rotate on the host through a controlled maintenance procedure, not by editing or replacing `/run/secrets` inside a container. Back up the original secret securely, preserve restrictive file permissions, update the relevant service's credential state, and recreate affected containers so file mounts and processes pick up the change.

- **Token encryption key:** replacing `TOKEN_ENCRYPTION_KEY` makes previously encrypted OAuth tokens unreadable. Plan reauthorization or a token migration before switching; retain the old key with matching backups.
- **Calendar secret:** the DJ replaces a leaked calendar link in the app: Gigs → CALENDAR LINK → NEW LINK. Replacing `ICAL_SECRET` invalidates booking links, and calendar links only where no link was made in the app. Update subscribers after the change.
- **Postgres password:** updating the secret file does not rotate the password inside an existing database. Coordinate the database change and API credentials.
- **Garage credentials:** rotate keys/tokens through Garage's supported administration flow, update their private files and configuration, verify object access, then revoke old credentials.
- **Plunk credentials:** the API bearer token (`PLUNK_API_KEY`) and the project API key live in `secrets/email.env`. Rotation requires replacing the value, restarting the API container, and verifying transactional email delivery against a test message (an invoice issuance creates a real `email_messages` row). Old tokens can be revoked on the Plunk side once the new one is verified.

Do not paste generated secrets into terminals, logs, or support requests. CORS and TLS settings do not substitute for user authentication or network restrictions.

## Email outbox (Phase 5)

Transactional email (invoices issued/paid/cancelled, agreement sent/signed/completed) is queued in `email_messages` and delivered by a background goroutine through the configured `EmailSender` (Plunk in production; see [`CONFIGURATION.md`](./CONFIGURATION.md#phase-5--plunk-and-document-storage)).

To inspect the outbox:

```bash
# Show recent + currently-retrying messages.
docker compose -f docker-compose.prod.yml exec db psql -U klubhub -d klubhub \
  -c "SELECT id, kind, status, attempts, last_error FROM email_messages
      ORDER BY created_at DESC LIMIT 50;"

# Replay anything stuck in 'failed':
curl -X POST http://127.0.0.1:8080/api/v1/finance/emails/{id}/retry
```

If delivery fails repeatedly, the row sits at `status='failed'` with
`attempts++` and `next_attempt_at = now + backoff(attempts)`. The
backoff is exponential; the maximum interval is bounded by config.
Once Plunk credentials are restored, the existing rows deliver on
the next retry tick — the outbox is durable.

## Persistent storage and resource monitoring

Inspect actual volume metadata and container mounts rather than assuming a host path such as `/var/lib/docker/volumes`: Docker Desktop and OrbStack store volumes inside a VM. Monitor Docker disk usage, host free space, and `docker stats`. Track PostgreSQL and Garage capacity separately and retain room for backup staging.

Project-scoped volumes isolate development and production. Old `klubhub-dj` volumes need [explicit reuse or migration](./SELF-HOSTING.md#upgrades-and-existing-installations); a new empty project is not an upgrade. Production has no host-published database port, so use controlled Compose exec access or a reviewed temporary maintenance arrangement.

## Stop and start

Use stop/start to pause the existing containers without removing data:

```bash
docker compose --env-file /dev/null -f docker-compose.prod.yml stop
docker compose --env-file /dev/null -f docker-compose.prod.yml start
```

Use setup again when you need to reconcile the selected stack, retaining the same configuration and tag. Follow the setup guide for upgrades rather than starting a second API instance to trigger migrations. For updates through the installer (`./klubhub update`), see [Updating](#updating).

`docker compose down` normally keeps named volumes. **`docker compose down -v` deletes persistent data and is only appropriate for explicitly disposable environments.** It is not a repair command. Do not delete old deployment volumes until a migration and recovery path have been verified.
