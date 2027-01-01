# 0008 — DJ: tenant isolation set by the connection pool

Status: Accepted (2026-12-21)

## Context
KlubHub DJ was built for one DJ per install. To serve many DJs from one app,
each DJ becomes a tenant and no query may ever return another DJ's rows.
Promoter does this with row level security and an explicit transaction per
tenant (ADR 0006). DJ has 35 tables and about 40 files that query the pool
directly; moving them all to that style is a rewrite.

## Decision
- One DJ is one tenant: a row in `tenants`. A self-hosted install has exactly
  one, created by the migration, and it owns all existing data.
- **The pool sets the tenant** (`platform/db`). Each time a connection is
  acquired, it gets `app.tenant_id` from the request's context. Repositories do
  not change. The tenant in the context comes only from the verified login,
  never from client input.
- Tenant tables have `tenant_id`, row level security and a `tenant_isolation`
  policy on `current_setting('app.tenant_id')::uuid`. `tenant_id` defaults to
  the same setting. Without a tenant both raise an error, as in ADR 0006.
- **The pool runs as `klubhub_dj_app`** (`SET ROLE`), because row level security
  does not apply to the shipped database user, a superuser. The role and its
  grants are created after the migrations on every boot. Installs need no new
  secret.
- No `FORCE`, unlike ADR 0006: the app never runs as the table owner, and
  `FORCE` makes `pg_dump` fail for an owner that is not a superuser.
- Foreign keys between tenant tables include `tenant_id`, because foreign key
  checks bypass row level security.
- A single-tenant install falls back to its only tenant when the context has
  none. The app refuses to start with more than one tenant until login exists.

## Order of work
1. Foundation, gigs and gig links (migration 041).
2. The other tables, one area per change. Each needs an isolation test, and its
   single-row and unique indexes become per tenant (EPK, billing profile,
   invoice numbers, social accounts, template names). Done: contacts and venues
   (migration 042); billing profile, invoices, payments and finance entries
   (043); stored documents, sent emails and agreements (044); outreach slots,
   templates, sent log and suppressions (045); tracklists and tracks (047);
   rider templates and gig riders (048); settings (049); the press kit and its
   exports (050); the Instagram account and scheduled posts (051).
3. Object storage keys, encryption keys and background workers per tenant. The
   EPK and the scheduled posts take image keys from the client, so they must
   check them.
4. Login (Zitadel) sets the tenant; shared mode opens the pool without a
   fallback and with a login role that is not a superuser. The calendar feed and
   the booking PDF are opened without a login, so their secret must then say
   which tenant they are for; `ICAL_SECRET` belongs to the whole install.

Until step 4 is done the app must not serve more than one DJ.

## Consequences
- A forgotten tenant fails loudly in shared mode. In a single-tenant install the
  fallback hides it, so isolation tests use a pool without a fallback or two
  tenants.
- One extra round trip to Postgres per acquired connection.
- The tenant is a session setting, so a transaction-mode pooler such as
  PgBouncer cannot sit between the app and Postgres.
- `SET ROLE` protects against forgotten filters, not against SQL injection,
  which could reset the role. Step 4 closes that.
- The database user must be able to create roles.
- `./klubhub rollback` keeps working: the login user has the install's tenant as
  its default, so an older version can still write.
- An older version that reads a table with `SELECT *` breaks when that table
  gains `tenant_id`. The gig repository did this for contacts and venues, so
  the release before migration 042 must already name the columns. Rolling back
  past that release makes the gig list fail; no data is lost.
- An older version whose `ON CONFLICT (column)` names a unique key that now
  includes `tenant_id` fails on that insert. Outreach suppressions did this, so
  the release before migration 045 must already use `ON CONFLICT DO NOTHING`.
  Rolling back past that release makes adding a suppression fail; existing ones
  still apply. The EPK content, the social account and the release checklist
  template did it too. v1.6.0 is the first release that saves without naming the
  key, so rolling back past it makes these saves fail.
- Work that outlives its request uses `context.WithoutCancel`, which keeps the
  tenant. `context.Background()` would lose it.

## Alternatives
- Promoter's explicit transactions (ADR 0006): stricter, but every DJ
  repository would be rewritten for the same guarantee in the database.
- `WHERE tenant_id = ...` in each query: one missed filter leaks data.
- One database per DJ: strong isolation, but an upgrade, a backup and a
  connection pool for each DJ.
