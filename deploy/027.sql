\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '4s';
SET LOCAL statement_timeout = '25s';
SET LOCAL search_path = public, pg_temp;
DO $$
BEGIN
 IF current_database() <> 'mothersden' OR (SELECT count(*) FROM schema_migrations) <> 26
   OR NOT EXISTS(SELECT FROM pg_roles WHERE rolname='mothersden_app' AND NOT rolbypassrls AND NOT rolsuper)
   OR has_schema_privilege('mothersden_app','public','CREATE')
   OR EXISTS (SELECT FROM pg_tables WHERE schemaname='public' AND tableowner <> current_user)
 THEN RAISE EXCEPTION 'Unexpected database, migration history, table ownership or runtime privileges'; END IF;
END $$;
\ir ../api/migrations/027_marketing.sql
INSERT INTO schema_migrations VALUES ('027_marketing.sql');
GRANT SELECT,INSERT,UPDATE ON marketing_posts TO mothersden_app;
GRANT SELECT,INSERT ON marketing_events TO mothersden_app;
GRANT EXECUTE ON FUNCTION marketing_ready(uuid),marketing_claim(text,text),marketing_finish(uuid,text) TO mothersden_app;
GRANT SELECT,INSERT,UPDATE,DELETE ON marketing_grants TO mothersden_app;
GRANT EXECUTE ON FUNCTION marketing_exchange(text,text,bytea,text,bytea),marketing_principal(bytea) TO mothersden_app;
GRANT SELECT,INSERT,UPDATE,DELETE ON meal_subscriptions TO mothersden_app;
COMMIT;
