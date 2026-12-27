\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '4s';
SET LOCAL statement_timeout = '25s';
SET LOCAL search_path = public, pg_temp;
DO $$
BEGIN
 IF current_database() <> 'mothersden' OR (SELECT count(*) FROM schema_migrations) <> 15
   OR NOT EXISTS(SELECT FROM pg_roles WHERE rolname='mothersden_app' AND NOT rolbypassrls AND NOT rolsuper)
   OR has_schema_privilege('mothersden_app','public','CREATE')
   OR EXISTS (SELECT FROM pg_tables WHERE schemaname='public' AND tableowner <> current_user)
 THEN RAISE EXCEPTION 'Unexpected database, migration history, table ownership or runtime privileges'; END IF;
END $$;
\ir ../api/migrations/016_menu_portions.sql
GRANT SELECT ON portion_rules, portion_catalogue, menu_portions TO mothersden_app;
INSERT INTO schema_migrations VALUES ('016_menu_portions.sql');
COMMIT;
