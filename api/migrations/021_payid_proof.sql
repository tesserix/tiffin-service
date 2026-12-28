-- Keep the original bank reference for every existing delivery.
ALTER TABLE order_days
  ADD COLUMN payid_proof_key text,
  ADD COLUMN use_order_reference boolean NOT NULL DEFAULT false;
ALTER TABLE order_days ALTER COLUMN use_order_reference SET DEFAULT true;

CREATE OR REPLACE VIEW day_collections WITH (security_invoker=true) AS
SELECT d.id AS day_id, o.payment_method,
  CASE WHEN o.payment_method <> 'payid' THEN ''
       WHEN d.use_order_reference THEN 'MD'||upper(left(o.id::text,8))||to_char(d.day,'MMDD')
       ELSE 'MD'||upper(left(replace(d.id::text,'-',''),12)) END AS payment_reference,
  CASE WHEN o.payment_method IN ('cod','payid') AND d.status <> 'cancelled' THEN
    d.total_cents + CASE WHEN d.day=(SELECT min(x.day) FROM order_days x WHERE x.order_id=d.order_id AND x.status<>'cancelled')
      THEN o.owed_applied_cents ELSE 0 END
    ELSE 0 END AS collect_cents
FROM order_days d JOIN orders o ON o.id=d.order_id;
