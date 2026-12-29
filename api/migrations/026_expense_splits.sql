CREATE TABLE expense_splits (
 entry_id uuid NOT NULL REFERENCES inventory_entries,
 revision integer NOT NULL CHECK (revision > 0),
 actor uuid NOT NULL REFERENCES users,
 payer_id uuid NOT NULL REFERENCES users,
 shares jsonb NOT NULL CHECK (jsonb_typeof(shares)='object' AND shares <> '{}'::jsonb),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(entry_id,revision)
);
ALTER TABLE expense_splits ENABLE ROW LEVEL SECURITY;
CREATE POLICY split_read ON expense_splits FOR SELECT USING (md_vendor());
CREATE POLICY split_write ON expense_splits FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());

CREATE TABLE expense_settlements (
 id uuid PRIMARY KEY,
 actor uuid NOT NULL REFERENCES users,
 sender uuid NOT NULL REFERENCES users,
 recipient uuid NOT NULL REFERENCES users,
 cents bigint NOT NULL CHECK (cents>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK (sender<>recipient)
);
ALTER TABLE expense_settlements ENABLE ROW LEVEL SECURITY;
CREATE POLICY settlement_read ON expense_settlements FOR SELECT USING (md_vendor());
CREATE POLICY settlement_write ON expense_settlements FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());

-- Until shared, a purchase is fully attributed to its payer. Older unknown payers
-- remain unallocated until an owner identifies them.
CREATE VIEW expense_allocations WITH (security_invoker=true) AS
 SELECT e.id,e.day,e.cents,coalesce(s.payer_id,e.payer_id) payer_id,
        coalesce(s.revision,0) revision,
        coalesce(s.shares,CASE WHEN e.payer_id IS NOT NULL THEN jsonb_build_object(e.payer_id,e.cents) ELSE '{}'::jsonb END) shares
 FROM inventory_entries e
 LEFT JOIN LATERAL (SELECT * FROM expense_splits WHERE entry_id=e.id ORDER BY revision DESC LIMIT 1) s ON true
 WHERE e.cents>0;

CREATE VIEW expense_balances WITH (security_invoker=true) AS
 WITH active AS (
   SELECT a.* FROM expense_allocations a
   WHERE payer_id IS NOT NULL AND NOT EXISTS (SELECT FROM inventory_voids WHERE entry_id=a.id)
 ), movements(id,paid,share,settled) AS (
   SELECT payer_id,cents,0,0 FROM active
   UNION ALL SELECT part.key::uuid,0,part.value::bigint,0 FROM active CROSS JOIN LATERAL jsonb_each_text(shares) part
   UNION ALL SELECT sender,0,0,cents FROM expense_settlements
   UNION ALL SELECT recipient,0,0,-cents FROM expense_settlements
 )
 SELECT id,sum(paid) paid,sum(share) share,sum(settled) settled,
        (sum(paid)-sum(share)+sum(settled))::bigint balance
 FROM movements GROUP BY id;

CREATE FUNCTION personal_expense_balance()
 RETURNS TABLE(paid bigint,share bigint,settled bigint,balance bigint)
 LANGUAGE sql STABLE SECURITY DEFINER SET search_path FROM CURRENT AS $$
 SELECT b.paid::bigint,b.share::bigint,b.settled::bigint,b.balance FROM expense_balances b WHERE b.id=md_actor()
$$;
REVOKE ALL ON FUNCTION personal_expense_balance() FROM PUBLIC;
