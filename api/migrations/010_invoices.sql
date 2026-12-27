-- Legacy orders have no checkout key. Retries are scoped to one customer.
ALTER TABLE orders ADD COLUMN request_id text, ADD COLUMN request_hash bytea,
  ADD CHECK ((request_id IS NULL) = (request_hash IS NULL)),
  ADD UNIQUE (user_id, request_id);
ALTER TABLE order_days ADD UNIQUE (order_id, day);
-- Size is part of the immutable line name at checkout.
ALTER TABLE order_lines ADD UNIQUE (order_day_id, item_id, name);
ALTER TABLE order_rewards ADD UNIQUE (order_day_id, reward_id);

CREATE TABLE invoices (
  order_id uuid PRIMARY KEY REFERENCES orders(id),
  issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  snapshot jsonb NOT NULL
);
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
CREATE POLICY invoice_owner ON invoices FOR SELECT USING (
  EXISTS (SELECT FROM orders o WHERE o.id=order_id)
);

-- Only the trigger and the migration owner may write financial snapshots.
CREATE FUNCTION issue_invoice(target uuid) RETURNS void LANGUAGE plpgsql
SET search_path FROM CURRENT AS $$
BEGIN
  -- Lock the parent before checking sibling days in a fresh READ COMMITTED snapshot.
  PERFORM 1 FROM orders WHERE id=target FOR UPDATE;
  IF EXISTS (SELECT FROM order_days WHERE order_id=target AND status NOT IN ('delivered','cancelled'))
     OR NOT EXISTS (SELECT FROM order_days WHERE order_id=target AND status='delivered')
  THEN RETURN; END IF;

  INSERT INTO invoices(order_id, snapshot)
  SELECT o.id, jsonb_build_object(
    'customer', coalesce(nullif(u.name,''),u.email), 'email',u.email,
    'method',o.payment_method, 'fees',o.owed_applied_cents,
    'days', (SELECT jsonb_agg(jsonb_build_object(
      'date',to_char(d.day,'YYYY-MM-DD'), 'delivery',d.delivery_fee_cents,
      'total',d.total_cents, 'received',d.payid_received_at IS NOT NULL,
      'reference',c.payment_reference,
      'lines',(SELECT jsonb_agg(jsonb_build_object('name',l.name,'qty',l.qty,'unit',l.unit_price_cents)
                ORDER BY l.name,l.id) FROM order_lines l WHERE l.order_day_id=d.id),
      'rewards',(SELECT jsonb_agg(jsonb_build_object('name',r.name,'qty',r.qty,'points',r.points_cost)
                  ORDER BY r.name,r.id) FROM order_rewards r WHERE r.order_day_id=d.id)
    ) ORDER BY d.day) FROM order_days d JOIN day_collections c ON c.day_id=d.id
      WHERE d.order_id=o.id AND d.status='delivered')
  ) FROM orders o JOIN users u ON u.id=o.user_id WHERE o.id=target
  ON CONFLICT (order_id) DO NOTHING;
END $$;
REVOKE ALL ON FUNCTION issue_invoice(uuid) FROM PUBLIC;

CREATE FUNCTION invoice_on_completion() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  PERFORM issue_invoice(NEW.order_id);
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION invoice_on_completion() FROM PUBLIC;
CREATE TRIGGER invoice_on_completion AFTER UPDATE OF status ON order_days
FOR EACH ROW WHEN (NEW.status IN ('delivered','cancelled') AND NEW.status <> OLD.status)
EXECUTE FUNCTION invoice_on_completion();

-- Issue outstanding invoices for already completed orders at migration time.
DO $$
DECLARE target uuid;
BEGIN
  FOR target IN SELECT DISTINCT order_id FROM order_days WHERE status='delivered'
  LOOP PERFORM issue_invoice(target); END LOOP;
END $$;

-- A transaction creates one complete order revision, including changes to its lines.
CREATE TABLE order_audit (
  revision bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id uuid NOT NULL REFERENCES orders(id),
  tx bigint NOT NULL DEFAULT txid_current(),
  actor uuid DEFAULT md_actor(),
  recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  document jsonb NOT NULL,
  archived_at timestamptz,
  UNIQUE(order_id,tx)
);
CREATE INDEX pending_archive ON order_audit(revision) WHERE archived_at IS NULL;
ALTER TABLE order_audit ENABLE ROW LEVEL SECURITY;
CREATE POLICY audit_read ON order_audit FOR SELECT USING (md_vendor() OR current_setting('md.scope',true)='archive');
CREATE POLICY archive_mark ON order_audit FOR UPDATE USING (current_setting('md.scope',true)='archive');

CREATE FUNCTION record_order(target uuid) RETURNS void LANGUAGE plpgsql
SET search_path FROM CURRENT AS $$
BEGIN
  IF EXISTS(SELECT FROM order_audit WHERE order_id=target AND tx=txid_current()) THEN RETURN; END IF;
  INSERT INTO order_audit(order_id,document)
  SELECT o.id, jsonb_build_object('order_id',o.id,'user_id',o.user_id,'created_at',o.created_at,
    'payment_method',o.payment_method,'carried_fees',o.owed_applied_cents,'entered_by',o.entered_by,
    'issued_at',i.issued_at,'invoice',i.snapshot,
    'days',(SELECT jsonb_agg(jsonb_build_object('day',d.day,'id',d.id,'status',d.status,
      'total_cents',d.total_cents,'delivery_fee_cents',d.delivery_fee_cents,
      'cancel_fee_cents',d.cancel_fee_cents,'received_at',d.payid_received_at,'verified_by',d.payid_received_by,
      'lines',(SELECT jsonb_agg(to_jsonb(l) ORDER BY l.id) FROM order_lines l WHERE l.order_day_id=d.id),
      'rewards',(SELECT jsonb_agg(to_jsonb(r) ORDER BY r.id) FROM order_rewards r WHERE r.order_day_id=d.id))
      ORDER BY d.day) FROM order_days d WHERE d.order_id=o.id))
    FROM orders o LEFT JOIN invoices i ON i.order_id=o.id WHERE o.id=target;
END $$;
REVOKE ALL ON FUNCTION record_order(uuid) FROM PUBLIC;
CREATE FUNCTION audit_order_change() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  PERFORM record_order(NEW.order_id);
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION audit_order_change() FROM PUBLIC;
CREATE CONSTRAINT TRIGGER order_revision AFTER INSERT OR UPDATE ON order_days
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION audit_order_change();
DO $$
DECLARE target uuid;
BEGIN
  FOR target IN SELECT id FROM orders LOOP PERFORM record_order(target); END LOOP;
END $$;

CREATE TABLE order_exports (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor uuid NOT NULL DEFAULT md_actor(),
  action text NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE order_exports ENABLE ROW LEVEL SECURITY;
CREATE POLICY log_export ON order_exports FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());
CREATE POLICY list_exports ON order_exports FOR SELECT USING (md_vendor());
