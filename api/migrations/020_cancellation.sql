ALTER TABLE order_days
  ADD COLUMN cancel_reason text NOT NULL DEFAULT '' CHECK (length(cancel_reason)<=400),
  ADD COLUMN cancelled_by text NOT NULL DEFAULT '' CHECK (cancelled_by IN ('','admin','customer')),
  ADD COLUMN cancel_actor uuid REFERENCES users(id);

CREATE OR REPLACE FUNCTION record_order(target uuid) RETURNS void LANGUAGE plpgsql
SET search_path FROM CURRENT AS $$
BEGIN
  IF EXISTS(SELECT FROM order_audit WHERE order_id=target AND tx=txid_current()) THEN RETURN; END IF;
  INSERT INTO order_audit(order_id,document)
  SELECT o.id, jsonb_build_object('order_id',o.id,'user_id',o.user_id,'created_at',o.created_at,
    'payment_method',o.payment_method,'carried_fees',o.owed_applied_cents,'entered_by',o.entered_by,
    'issued_at',i.issued_at,'invoice',i.snapshot,
    'days',(SELECT jsonb_agg(jsonb_build_object('day',d.day,'id',d.id,'status',d.status,
      'total_cents',d.total_cents,'delivery_fee_cents',d.delivery_fee_cents,
      'cancel_reason',d.cancel_reason,'cancelled_by',d.cancelled_by,'cancel_actor',d.cancel_actor,
      'cancel_fee_cents',d.cancel_fee_cents,'received_at',d.payid_received_at,'verified_by',d.payid_received_by,
      'lines',(SELECT jsonb_agg(to_jsonb(l) ORDER BY l.id) FROM order_lines l WHERE l.order_day_id=d.id),
      'rewards',(SELECT jsonb_agg(to_jsonb(r) ORDER BY r.id) FROM order_rewards r WHERE r.order_day_id=d.id))
      ORDER BY d.day) FROM order_days d WHERE d.order_id=o.id))
    FROM orders o LEFT JOIN invoices i ON i.order_id=o.id WHERE o.id=target;
END $$;
