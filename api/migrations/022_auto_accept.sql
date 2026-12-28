ALTER TABLE order_days ADD COLUMN auto_accepted_at timestamptz;
CREATE INDEX due_deliveries ON order_days(deliver_at) WHERE status='placed';

-- Keep the customer event and use a single distinct staff alert for the team.
CREATE OR REPLACE FUNCTION order_event() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  IF TG_OP='UPDATE' AND NEW.status='accepted' AND OLD.status='placed' AND NEW.auto_accepted_at IS NOT NULL THEN
    INSERT INTO notifications(recipient,staff,kind,subject)
      SELECT user_id,false,'order.accepted',NEW.day::text FROM orders WHERE id=NEW.order_id;
    INSERT INTO notifications(recipient,staff,kind,subject)
      SELECT u.id,true,'order.auto_accepted',NEW.day::text||' · #'||upper(left(NEW.order_id::text,8))
      FROM users u WHERE u.email IN (SELECT email FROM admin_emails UNION SELECT email FROM chef_emails);
  ELSIF TG_OP='INSERT' OR NEW.status<>OLD.status OR NEW.total_cents<>OLD.total_cents THEN
    PERFORM notify_kitchen((SELECT user_id FROM orders WHERE id=NEW.order_id),
      'order.' || CASE WHEN TG_OP='UPDATE' AND NEW.status=OLD.status THEN 'updated' ELSE NEW.status END,
      NEW.day::text);
  END IF;
  RETURN NEW;
END $$;

-- The bell uses vendor scope. Only expose the chef's own automatic alerts.
CREATE POLICY chef_alerts ON notifications USING (
  recipient=md_actor() AND staff AND kind='order.auto_accepted'
  AND current_setting('md.scope',true)='vendor'
  AND EXISTS (SELECT FROM users u JOIN chef_emails c USING(email) WHERE u.id=md_actor())
);

CREATE FUNCTION accept_due_deliveries() RETURNS integer LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
DECLARE affected integer;
BEGIN
  IF current_setting('md.scope',true) IS DISTINCT FROM 'acceptance' THEN
    RAISE insufficient_privilege;
  END IF;
  WITH due AS (
    SELECT id FROM order_days WHERE status='placed'
      AND deliver_at>now() AND deliver_at<=now()+interval '4 hours'
    ORDER BY deliver_at,id LIMIT 100 FOR UPDATE SKIP LOCKED
  )
  UPDATE order_days d SET status='accepted', auto_accepted_at=now()
    FROM due WHERE d.id=due.id AND d.status='placed';
  GET DIAGNOSTICS affected = ROW_COUNT;
  RETURN affected;
END $$;
REVOKE ALL ON FUNCTION accept_due_deliveries() FROM PUBLIC;
