-- Validate both claims once at the identity boundary, including indirect policies.
CREATE OR REPLACE FUNCTION md_actor() RETURNS uuid LANGUAGE sql STABLE SECURITY DEFINER
SET search_path FROM CURRENT AS $$
 SELECT id FROM users WHERE id=nullif(current_setting('md.actor',true),'')::uuid
 AND email=current_setting('md.email',true)
 AND current_setting('md.scope',true) IN ('customer','vendor','fulfilment')
$$;

CREATE OR REPLACE VIEW queue_position WITH (security_barrier=true) AS
 SELECT position, waiting FROM (
   SELECT user_id, count(*) OVER w AS position,
          count(*) FILTER (WHERE state='waiting') OVER w AS waiting
   FROM chat_threads WHERE state IN ('active','waiting')
   WINDOW w AS (ORDER BY ticket)
 ) ranks WHERE user_id=md_actor();

-- Shared by one kitchen. Public routes project only customer-facing fields.
DO $$
DECLARE relation text;
BEGIN
 FOREACH relation IN ARRAY ARRAY['items','item_components','item_images','item_sizes',
   'menu_days','day_overrides','rewards','settings'] LOOP
   EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',relation);
   EXECUTE format('CREATE POLICY shared_read ON %I FOR SELECT USING (true)',relation);
   EXECUTE format('CREATE POLICY manage ON %I USING (md_vendor()) WITH CHECK (md_vendor())',relation);
 END LOOP;
END $$;

-- A visible parent order does not authorize every delivery in the basket.
CREATE FUNCTION md_work_day(service_day date, state text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT service_day BETWEEN (now() AT TIME ZONE 'Australia/Melbourne')::date-1
                        AND (now() AT TIME ZONE 'Australia/Melbourne')::date+14
 AND ((md_worker('chef') AND state<>'cancelled')
   OR (md_worker('driver') AND state IN ('ready','out_for_delivery','delivered')))
$$;
CREATE OR REPLACE FUNCTION md_work_order(target uuid) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path FROM CURRENT AS $$
 SELECT md_worker('either') AND EXISTS(
  SELECT FROM order_days d WHERE d.order_id=target AND md_work_day(d.day,d.status))
$$;
ALTER POLICY self ON orders USING (md_vendor() OR
 (current_setting('md.scope',true)='customer' AND user_id=md_actor()));
ALTER POLICY self ON order_days USING (EXISTS(
 SELECT FROM orders o WHERE o.id=order_id AND (md_vendor() OR
 (current_setting('md.scope',true)='customer' AND o.user_id=md_actor()))));
CREATE POLICY work_read ON order_days FOR SELECT USING (md_work_day(day,status));
ALTER POLICY work_status ON order_days USING (md_work_day(day,status))
 WITH CHECK (md_work_day(day,status) AND
 ((md_worker('chef') AND status IN ('accepted','preparing','ready'))
 OR (md_worker('driver') AND status IN ('out_for_delivery','delivered'))));
ALTER POLICY team_history ON kitchen_events USING (md_worker('either')
 AND EXISTS(SELECT FROM order_days d WHERE d.id=day_id));
ALTER POLICY team_log ON kitchen_events WITH CHECK (actor=md_actor() AND md_worker('either')
 AND EXISTS(SELECT FROM order_days d WHERE d.id=day_id));
ALTER POLICY invoice_owner ON invoices USING (md_vendor() OR
 (current_setting('md.scope',true)='customer' AND EXISTS(SELECT FROM orders o WHERE o.id=order_id AND o.user_id=md_actor())));
ALTER POLICY points_read ON points_ledger USING (md_worker('driver') AND reason='earn'
 AND EXISTS(SELECT FROM orders o WHERE o.user_id=points_ledger.user_id));

-- Compute the carried fee against the entire order even when an earlier day
-- is hidden from a driver. Return only a flag for an authorized delivery.
CREATE FUNCTION md_first_collection(target uuid) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path FROM CURRENT AS $$
 SELECT EXISTS(SELECT FROM order_days d JOIN orders o ON o.id=d.order_id
 WHERE d.id=target AND (md_vendor() OR o.user_id=md_actor() OR md_work_day(d.day,d.status))
 AND d.day=(SELECT min(x.day) FROM order_days x WHERE x.order_id=d.order_id AND x.status<>'cancelled'))
$$;

CREATE OR REPLACE VIEW day_collections WITH (security_invoker=true) AS
SELECT d.id AS day_id, o.payment_method,
  CASE WHEN o.payment_method <> 'payid' THEN ''
       WHEN d.use_order_reference THEN 'MD'||upper(left(o.id::text,8))||to_char(d.day,'MMDD')
       ELSE 'MD'||upper(left(replace(d.id::text,'-',''),12)) END AS payment_reference,
  CASE WHEN o.payment_method IN ('cod','payid') AND d.status <> 'cancelled' THEN
    d.total_cents + CASE WHEN CASE WHEN current_setting('md.scope',true)='fulfilment'
      THEN md_first_collection(d.id)
      ELSE d.day=(SELECT min(x.day) FROM order_days x WHERE x.order_id=d.order_id AND x.status<>'cancelled') END
      THEN o.owed_applied_cents ELSE 0 END
    ELSE 0 END AS collect_cents
FROM order_days d JOIN orders o ON o.id=d.order_id;
