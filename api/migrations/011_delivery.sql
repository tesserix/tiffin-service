-- Dispatch records commit with their source. Never enqueue drafts or message bodies.
CREATE TABLE delivery_outbox (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  stream text NOT NULL,
  payload jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz
);
CREATE INDEX unsent_stream ON delivery_outbox(stream,id) WHERE published_at IS NULL;
CREATE INDEX unsent_delivery ON delivery_outbox(id) WHERE published_at IS NULL;
ALTER TABLE delivery_outbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY delivery_read ON delivery_outbox FOR SELECT USING (current_setting('md.scope',true)='delivery');
CREATE POLICY delivery_ack ON delivery_outbox FOR UPDATE USING (current_setting('md.scope',true)='delivery');

CREATE FUNCTION queue_chat_refresh() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  INSERT INTO delivery_outbox(stream,payload)
  VALUES ('chat-'||NEW.thread_id,jsonb_build_object('kind','refresh','room',NEW.thread_id::text||'-'||(SELECT ticket::text FROM chat_threads WHERE id=NEW.thread_id)));
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION queue_chat_refresh() FROM PUBLIC;
CREATE TRIGGER deliver_message AFTER INSERT ON chat_messages
FOR EACH ROW EXECUTE FUNCTION queue_chat_refresh();

-- One event per order revision, not per cart line or day.
CREATE INDEX audit_order_revision ON order_audit(order_id,revision DESC);
CREATE FUNCTION queue_order_email() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
DECLARE
  previous jsonb;
  event text;
  changed jsonb;
  recipient text;
BEGIN
  SELECT document INTO previous FROM order_audit
    WHERE order_id=NEW.order_id AND revision<NEW.revision ORDER BY revision DESC LIMIT 1;
  SELECT email INTO STRICT recipient FROM users WHERE id=(NEW.document->>'user_id')::uuid;
  SELECT jsonb_agg(jsonb_build_object(
    'date',d->'day','status',d->'status','total',d->'total_cents',
    'delivery',d->'delivery_fee_cents','fee',d->'cancel_fee_cents',
    'received',d->>'received_at' IS NOT NULL,
    'items',(SELECT jsonb_agg(jsonb_build_object('name',l->'name','qty',l->'qty','unit',l->'unit_price_cents'))
             FROM jsonb_array_elements(nullif(d->'lines','null')) l),
    'rewards',(SELECT jsonb_agg(jsonb_build_object('name',r->'name','qty',r->'qty'))
             FROM jsonb_array_elements(nullif(d->'rewards','null')) r)
    ) ORDER BY d->>'day'),
    min(CASE WHEN previous IS NULL THEN 'placed' WHEN d->>'status'=old_day->>'status' THEN 'updated' ELSE d->>'status' END)
    INTO changed,event
    FROM jsonb_array_elements(NEW.document->'days') d
    LEFT JOIN jsonb_array_elements(previous->'days') old_day ON old_day->>'id'=d->>'id'
    WHERE d IS DISTINCT FROM old_day AND d->>'status' NOT IN ('preparing','ready');
  IF changed IS NULL THEN RETURN NEW; END IF;
  INSERT INTO delivery_outbox(stream,payload) VALUES ('order-'||NEW.order_id,jsonb_build_object(
    'kind','email','event',event,'recipient',recipient,'order',NEW.order_id,
    'method',NEW.document->'payment_method','carried',NEW.document->'carried_fees',
    'invoiced',NEW.document->>'issued_at' IS NOT NULL,'days',changed));
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION queue_order_email() FROM PUBLIC;
CREATE TRIGGER deliver_order AFTER INSERT ON order_audit
FOR EACH ROW EXECUTE FUNCTION queue_order_email();

ALTER TABLE chat_threads ADD COLUMN customer_delivered_seq bigint NOT NULL DEFAULT 0,
  ADD COLUMN owner_delivered_seq bigint NOT NULL DEFAULT 0;
