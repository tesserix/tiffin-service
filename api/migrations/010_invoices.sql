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
