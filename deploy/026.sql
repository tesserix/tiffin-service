\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '4s';
SET LOCAL statement_timeout = '25s';
SET LOCAL search_path = public, pg_temp;
DO $$
BEGIN
 IF current_database() <> 'mothersden' OR (SELECT count(*) FROM schema_migrations) <> 25
   OR NOT EXISTS(SELECT FROM pg_roles WHERE rolname='mothersden_app' AND NOT rolbypassrls AND NOT rolsuper)
   OR has_schema_privilege('mothersden_app','public','CREATE')
   OR EXISTS (SELECT FROM pg_tables WHERE schemaname='public' AND tableowner <> current_user)
 THEN RAISE EXCEPTION 'Unexpected database, migration history, table ownership or runtime privileges'; END IF;
END $$;
\ir ../api/migrations/026_expense_splits.sql
INSERT INTO schema_migrations VALUES ('026_expense_splits.sql');
GRANT SELECT, INSERT ON expense_splits, expense_settlements TO mothersden_app;
GRANT SELECT ON expense_allocations, expense_balances TO mothersden_app;
GRANT EXECUTE ON FUNCTION personal_expense_balance() TO mothersden_app;
COMMIT;
