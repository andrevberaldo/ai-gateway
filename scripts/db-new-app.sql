-- Creates (or updates) the login role and schema of one app on the shared Postgres.
-- Run it as the Postgres admin user; it is safe to run again.
--
--   psql "$ADMIN_DATABASE_URL" -v ON_ERROR_STOP=1 -v app=my_app -v pw="$MY_APP_PASSWORD" \
--        -v move_public=no -f scripts/db-new-app.sql
--
-- app          role and schema name (the role's default search_path is its schema, then public,
--              where shared extensions such as pgvector live)
-- pw           the role's password
-- move_public  "yes" moves every table in the public schema into the app's schema; use it once,
--              to migrate an app whose tables were created in public
--
-- The app then connects as that role and sets DATABASE_SCHEMA (or search_path) to its schema.
SELECT format('CREATE ROLE %I LOGIN', :'app') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'app')\gexec
ALTER ROLE :"app" WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'pw';
ALTER ROLE :"app" SET search_path = :"app", public;
BEGIN;
CREATE SCHEMA IF NOT EXISTS :"app" AUTHORIZATION :"app";
REVOKE ALL ON SCHEMA :"app" FROM PUBLIC;
SELECT format('ALTER TABLE public.%I SET SCHEMA %I', tablename, :'app') FROM pg_tables WHERE schemaname = 'public' AND :'move_public' = 'yes'\gexec
SELECT format('ALTER TABLE %I.%I OWNER TO %I', schemaname, tablename, :'app') FROM pg_tables WHERE schemaname = :'app'\gexec
COMMIT;
SELECT 'setup ok: ' || :'app' || ' tables=' || count(*) AS result FROM pg_tables WHERE schemaname = :'app';
