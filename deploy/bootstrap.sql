-- One-time initialization only. Run with psql -X, authenticated to postgres.
\set ON_ERROR_STOP on
SET lock_timeout = '5s';
SET statement_timeout = '60s';
DO $$
BEGIN
  IF current_database() <> 'postgres'
     OR EXISTS (SELECT FROM pg_database WHERE datname = 'mothersden')
     OR EXISTS (SELECT FROM pg_roles WHERE rolname = 'mothersden_app') THEN
    RAISE EXCEPTION 'Wrong maintenance database or Mother’s Den already exists';
  END IF;
END $$;
CREATE ROLE mothersden_app NOLOGIN NOCREATEDB NOCREATEROLE CONNECTION LIMIT 8;
CREATE DATABASE mothersden TEMPLATE template0 ENCODING 'UTF8' ALLOW_CONNECTIONS false;
REVOKE ALL ON DATABASE mothersden FROM PUBLIC;
GRANT CONNECT ON DATABASE mothersden TO mothersden_app;
ALTER DATABASE mothersden ALLOW_CONNECTIONS true;
\connect mothersden
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE TABLE schema_migrations (name text PRIMARY KEY);
\ir ../api/migrations/001_init.sql
\ir ../api/migrations/002_pii_access.sql
\ir ../api/migrations/003_loyalty_and_availability.sql
\ir ../api/migrations/004_item_images.sql
\ir ../api/migrations/005_thali_sizes.sql
\ir ../api/migrations/006_chat.sql
\ir ../api/migrations/007_chat_activity.sql
\ir ../api/migrations/008_payid.sql
INSERT INTO schema_migrations VALUES
  ('001_init.sql'), ('002_pii_access.sql'), ('003_loyalty_and_availability.sql'),
  ('004_item_images.sql'), ('005_thali_sizes.sql'), ('006_chat.sql'),
  ('007_chat_activity.sql'), ('008_payid.sql');
GRANT USAGE ON SCHEMA public TO mothersden_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO mothersden_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO mothersden_app;
REVOKE INSERT, UPDATE, DELETE ON schema_migrations, admin_emails, chef_emails FROM mothersden_app;
INSERT INTO admin_emails(email) VALUES (lower(trim(:'owner')));
COMMIT;
-- Remain NOLOGIN until the operator sets a SCRAM password from the
-- dedicated secret over the approved private connection and enables login.
