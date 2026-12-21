-- The role the DJ app runs its queries as (ADR 0008). Row level security does
-- not apply to superusers or table owners, and the shipped database user is
-- both, so the pool switches to this role (platform/db).
--
-- Runs after the migrations on every boot, not as a migration: roles are not in
-- a pg_dump, so a restored database needs it again, and new tables need grants.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'klubhub_dj_app') THEN
        CREATE ROLE klubhub_dj_app NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;
GRANT klubhub_dj_app TO CURRENT_USER;
GRANT USAGE ON SCHEMA public TO klubhub_dj_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO klubhub_dj_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO klubhub_dj_app;
REVOKE ALL ON tenants, goose_db_version FROM klubhub_dj_app;

-- `./klubhub rollback` keeps the database, and older versions connect as the
-- login user and know no tenant. Give that user the only tenant as its default
-- so they can still write. The pool sets its own tenant on every acquire.
DO $$
BEGIN
    IF (SELECT count(*) FROM tenants) = 1 THEN
        EXECUTE format('ALTER ROLE CURRENT_USER IN DATABASE %I SET app.tenant_id = %L',
            current_database(), (SELECT id FROM tenants));
    END IF;
END
$$;
