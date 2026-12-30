\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '4s';
SET LOCAL statement_timeout = '25s';
SET LOCAL search_path = public, pg_temp;
DO $$
BEGIN
 IF current_database() <> 'mothersden' OR (SELECT count(*) FROM schema_migrations) <> 29
   OR NOT EXISTS(SELECT FROM pg_roles WHERE rolname='mothersden_app' AND NOT rolbypassrls AND NOT rolsuper)
   OR has_schema_privilege('mothersden_app','public','CREATE')
   OR EXISTS (SELECT FROM pg_tables WHERE schemaname='public' AND tableowner <> current_user)
 THEN RAISE EXCEPTION 'Unexpected database, migration history, table ownership or runtime privileges'; END IF;
END $$;
\ir ../api/migrations/030_marketing_security.sql
INSERT INTO schema_migrations VALUES ('030_marketing_security.sql');
GRANT SELECT,UPDATE ON marketing_controls TO mothersden_app;
GRANT SELECT,INSERT,UPDATE(lease) ON marketing_audit TO mothersden_app;
GRANT EXECUTE ON FUNCTION marketing_sessions(),marketing_revoke_all() TO mothersden_app;
COMMIT;
