-- Disposable hosted fixture only.
\set ON_ERROR_STOP on
BEGIN;
INSERT INTO users(email) VALUES ('orders-fixture@example.test') RETURNING id AS customer \gset
INSERT INTO orders(user_id,payment_method) VALUES (:'customer','cod') RETURNING id AS purchase \gset
INSERT INTO order_days(order_id,day,deliver_at,items_cents,delivery_fee_cents,total_cents,address_text,distance_km)
SELECT :'purchase',current_date+n,now(),1200,200,1400,'not for delivery',1 FROM generate_series(1,2) n;
SET CONSTRAINTS ALL IMMEDIATE;
DO $$
BEGIN
  IF (SELECT count(*) FROM delivery_outbox) <> 1 OR
     (SELECT jsonb_array_length(payload->'days') FROM delivery_outbox) <> 2 OR
     EXISTS (SELECT FROM delivery_outbox WHERE payload::text LIKE '%not for delivery%')
  THEN RAISE EXCEPTION 'expected one minimal multi-day confirmation'; END IF;
END $$;
INSERT INTO chat_threads(user_id) VALUES (:'customer') RETURNING id AS room \gset
INSERT INTO chat_messages(thread_id,sender_role,sender_id,body,client_msg_id)
VALUES (:'room','customer',:'customer','private message','fixture01');
SET LOCAL ROLE mothersden_app;
SET LOCAL md.actor = :'customer';
SET LOCAL md.scope = 'customer';
DO $$
BEGIN
  IF EXISTS(SELECT FROM delivery_outbox) THEN RAISE EXCEPTION 'customer can read outbox'; END IF;
END $$;
SET LOCAL md.scope = 'delivery';
DO $$
BEGIN
  IF (SELECT count(*) FROM delivery_outbox) <> 2 OR
     EXISTS (SELECT FROM delivery_outbox WHERE payload::text LIKE '%private message%')
  THEN RAISE EXCEPTION 'unexpected message scope'; END IF;
  UPDATE delivery_outbox SET published_at=now() WHERE published_at IS NULL;
  IF NOT FOUND THEN RAISE EXCEPTION 'cannot acknowledge'; END IF;
END $$;
ROLLBACK;
