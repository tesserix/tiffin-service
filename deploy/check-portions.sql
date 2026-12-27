-- Hosted disposable database only. Prove the existing catalogue can be
-- linked, edited and rolled back before exercising the regular release script.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '4s';
SET LOCAL statement_timeout = '25s';
INSERT INTO items(name,kind,price_cents) VALUES ('Chicken Curry · 250 ml','item',900);
\ir ../api/migrations/016_menu_portions.sql
UPDATE portion_rules SET pieces=8, amount=275, updated_at=now()
WHERE profile='chicken' AND size='small';
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM menu_portions WHERE display_name='Chicken Curry · 275 ml' AND label='8 chicken pieces')
  THEN RAISE EXCEPTION 'Serving change not reflected on existing dish'; END IF;
END $$;
ROLLBACK;
