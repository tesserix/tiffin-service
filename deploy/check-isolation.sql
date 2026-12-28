-- Only for the disposable hosted PostgreSQL service.
\set ON_ERROR_STOP on
\connect mothersden
BEGIN;
INSERT INTO users(id,email) VALUES
 ('00000000-0000-0000-0000-000000000001','one@example.test'),
 ('00000000-0000-0000-0000-000000000002','two@example.test'),
 ('00000000-0000-0000-0000-000000000003','owner@example.test');
INSERT INTO orders(id,user_id,payment_method)
 SELECT id,id,'cod' FROM users WHERE email <> 'owner@example.test';
INSERT INTO order_days(id,order_id,day,deliver_at,items_cents,delivery_fee_cents,total_cents,address_text,distance_km,phone)
 SELECT id,id,current_date,now(),100,0,100,'private',1,'private' FROM orders;
INSERT INTO items(id,name,kind,price_cents) VALUES ('00000000-0000-0000-0000-000000000004','Rice','item',100);
INSERT INTO order_lines(order_day_id,item_id,name,unit_price_cents,qty)
 SELECT id,'00000000-0000-0000-0000-000000000004','Rice',100,1 FROM order_days;
INSERT INTO chat_threads(id,user_id) SELECT id,user_id FROM orders;
INSERT INTO chat_messages(thread_id,sender_id,sender_role,body,client_msg_id)
 SELECT id,user_id,'customer','private','fixture1' FROM orders;
SET LOCAL ROLE mothersden_app;
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM public_community WHERE customers=2 AND orders IS NULL) THEN
    RAISE EXCEPTION 'Public aggregate must exclude staff and suppress small order totals';
  END IF;
  IF EXISTS (SELECT FROM users) OR EXISTS (SELECT FROM day_collections)
    OR EXISTS (SELECT FROM orders) OR EXISTS (SELECT FROM admin_emails)
    OR EXISTS (SELECT FROM chat_messages) THEN
    RAISE EXCEPTION 'Unscoped requests can see private rows';
  END IF;
END $$;
SET LOCAL md.actor = '00000000-0000-0000-0000-000000000001';
SET LOCAL md.email = 'one@example.test';
SET LOCAL md.scope = 'customer';
DO $$
BEGIN
  IF (SELECT count(*) FROM users) <> 1 OR (SELECT count(*) FROM order_days) <> 1
    OR (SELECT count(*) FROM day_collections) <> 1 OR (SELECT count(*) FROM chat_messages) <> 1
    OR (SELECT count(*) FROM order_lines) <> 1 OR (SELECT count(*) FROM notifications) <> 1
    OR (SELECT meals FROM daily_bookings WHERE day=current_date) IS DISTINCT FROM 2 THEN
    RAISE EXCEPTION 'Customer scope or global capacity incorrect';
  END IF;
  UPDATE users SET name='unauthorized' WHERE email='two@example.test';
  IF FOUND THEN RAISE EXCEPTION 'Updated a different profile'; END IF;
  DELETE FROM order_lines WHERE order_day_id='00000000-0000-0000-0000-000000000002';
  IF FOUND THEN RAISE EXCEPTION 'Deleted another order line'; END IF;
  BEGIN
    INSERT INTO orders(user_id,payment_method) VALUES ('00000000-0000-0000-0000-000000000002','cod');
    RAISE EXCEPTION 'Created another customer’s order';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
  UPDATE chat_threads SET ticket=1,state='waiting';
  IF NOT FOUND THEN RAISE EXCEPTION 'Own chat unavailable'; END IF;
  UPDATE order_days SET status='cancelled';
  IF NOT FOUND THEN RAISE EXCEPTION 'Own order unavailable'; END IF;
END $$;
SET LOCAL md.scope = 'vendor';
DO $$
BEGIN
  IF (SELECT count(*) FROM users) <> 1 THEN RAISE EXCEPTION 'Vendor URL bypassed allowlist'; END IF;
END $$;
SET LOCAL md.actor = '00000000-0000-0000-0000-000000000003';
SET LOCAL md.email = 'owner@example.test';
DO $$
BEGIN
  IF (SELECT count(*) FROM users) <> 3 OR (SELECT count(*) FROM order_days) <> 2
    OR (SELECT count(*) FROM notifications WHERE staff) <> 4 THEN
    RAISE EXCEPTION 'Owner access or order and chat notifications failed';
  END IF;
END $$;
UPDATE order_days SET status='delivered' WHERE status='placed';
DO $$
BEGIN
  IF (SELECT count(*) FROM invoices) <> 1 OR has_table_privilege(current_user,'invoices','UPDATE') THEN
    RAISE EXCEPTION 'Expected one read-only invoice for delivered order';
  END IF;
END $$;
SET CONSTRAINTS ALL IMMEDIATE;
INSERT INTO inventory_entries(id,actor,day,kind,label,unit,milli,cents,note)
VALUES(gen_random_uuid(),md_actor(),current_date,'purchase','Rice','kg',1000,250,'fixture');
INSERT INTO kitchen_events(day_id,actor,action) SELECT id,md_actor(),'delivered' FROM order_days WHERE status='delivered';
INSERT INTO order_exports(action) VALUES ('report');
INSERT INTO item_recipes(item_id,servings,ingredients,steps,notes,updated_by)
VALUES ('00000000-0000-0000-0000-000000000004',2,'150 g rice','Steam','',md_actor());
DO $$
BEGIN
  IF (SELECT count(*) FROM order_audit) <> 2 THEN RAISE EXCEPTION 'Expected two revisions'; END IF;
END $$;
SET LOCAL md.scope = 'customer';
SET LOCAL md.actor = '00000000-0000-0000-0000-000000000001';
SET LOCAL md.email = 'one@example.test';
DO $$
BEGIN
  IF EXISTS (SELECT FROM item_recipes) THEN RAISE EXCEPTION 'customer read kitchen recipe'; END IF;
  IF EXISTS (SELECT FROM inventory_live) OR EXISTS (SELECT FROM kitchen_events)
     OR has_table_privilege(current_user,'inventory_entries','UPDATE') THEN
    RAISE EXCEPTION 'Kitchen history or inventory exposed';
  END IF;
  IF EXISTS (SELECT FROM order_audit) OR EXISTS (SELECT FROM order_exports) OR EXISTS (SELECT FROM invoices) THEN RAISE EXCEPTION 'Another customer invoice visible'; END IF;
END $$;
SET LOCAL md.scope = 'vendor';
SET LOCAL md.actor = '00000000-0000-0000-0000-000000000003';
SET LOCAL md.email = 'owner@example.test';
DO $$
BEGIN
 IF set_team_member('one@example.test',false,true,true) IS NOT TRUE THEN
    RAISE EXCEPTION 'owner failed to assign two roles';
 END IF;
 IF set_team_member('owner@example.test',false,false,false) THEN
    RAISE EXCEPTION 'owner changed own access';
 END IF;
 IF (SELECT count(*) FROM team_members)<>2 THEN
    RAISE EXCEPTION 'team list incorrect';
 END IF;
END $$;
SET LOCAL md.scope = 'fulfilment';
SET LOCAL md.actor = '00000000-0000-0000-0000-000000000001';
SET LOCAL md.email = 'one@example.test';
DO $$
BEGIN
 IF (SELECT count(*) FROM item_recipes) <> 1 THEN RAISE EXCEPTION 'chef cannot read recipe'; END IF;
 UPDATE item_recipes SET servings=4;
 IF FOUND THEN RAISE EXCEPTION 'chef changed recipe'; END IF;
 UPDATE portion_rules SET pieces=pieces+1 WHERE profile='chicken' AND size='small';
 IF NOT FOUND THEN RAISE EXCEPTION 'chef cannot update portions'; END IF;
 IF md_worker('chef') IS NOT TRUE OR md_worker('driver') IS NOT TRUE
    OR EXISTS (SELECT FROM inventory_live) OR EXISTS(SELECT FROM team_members)
    OR set_team_member('one@example.test',true,true,true)
    OR NOT EXISTS(SELECT FROM kitchen_lines WHERE order_day_id='00000000-0000-0000-0000-000000000002') THEN
    RAISE EXCEPTION 'worker scope incorrect';
 END IF;
 PERFORM id FROM users WHERE id='00000000-0000-0000-0000-000000000002' FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'driver cannot lock customer for points'; END IF;
END $$;
SET LOCAL md.scope = 'customer';
DO $$
BEGIN
 UPDATE portion_rules SET pieces=pieces+1 WHERE profile='chicken' AND size='small';
 IF FOUND THEN RAISE EXCEPTION 'customer scope changed portions'; END IF;
 IF md_worker('either') OR (SELECT count(*) FROM order_days)<>1 OR EXISTS(SELECT FROM kitchen_events) THEN
   RAISE EXCEPTION 'customer portal inherited worker scope';
 END IF;
END $$;
RESET ROLE;
DO $$ BEGIN
 IF NOT EXISTS (SELECT FROM portion_changes WHERE actor='00000000-0000-0000-0000-000000000001'
    AND profile='chicken' AND size='small' AND revision=2 AND old_pieces=2 AND pieces=3)
 THEN RAISE EXCEPTION 'missing chef audit record'; END IF;
END $$;
INSERT INTO reviews(user_id,order_day_id,item_id,rating,comment,shared)
 SELECT o.user_id,d.id,l.item_id,5,'fixture',false FROM orders o JOIN order_days d ON d.order_id=o.id
 JOIN order_lines l ON l.order_day_id=d.id WHERE d.status='delivered';
DO $$ BEGIN
 IF EXISTS(SELECT FROM review_public) THEN RAISE EXCEPTION 'private review visible'; END IF;
END $$;
UPDATE reviews SET shared=true;
SET LOCAL ROLE mothersden_app;
SET LOCAL md.scope='fulfilment';
INSERT INTO review_replies(review_id,actor,message) SELECT id,md_actor(),'Thank you' FROM review_public;
SET LOCAL md.scope='customer';
DO $$ BEGIN
 IF (SELECT count(*) FROM review_public)<>1 OR EXISTS(SELECT FROM reviews)
    OR (SELECT jsonb_array_length(replies) FROM review_public)<>1 THEN RAISE EXCEPTION 'review privacy'; END IF;
 BEGIN
   INSERT INTO review_replies(review_id,actor,message) SELECT id,md_actor(),'fake' FROM review_public;
   RAISE EXCEPTION 'customer replied as staff';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END $$;
-- A request must not be able to trigger the scheduled transition.
DO $$ BEGIN
  PERFORM accept_due_deliveries();
  RAISE EXCEPTION 'customer triggered acceptance';
EXCEPTION WHEN insufficient_privilege THEN NULL;
END $$;
RESET ROLE;
UPDATE order_days SET deliver_at=now()+interval '4 hours 1 minute',status='placed'
 WHERE id='00000000-0000-0000-0000-000000000002';
SET LOCAL ROLE mothersden_app;
SET LOCAL md.scope='acceptance';
DO $$ BEGIN
  IF accept_due_deliveries()<>0 THEN RAISE EXCEPTION 'accepted too early'; END IF;
END $$;
RESET ROLE;
UPDATE order_days SET deliver_at=now()+interval '4 hours'
 WHERE id='00000000-0000-0000-0000-000000000002';
SET LOCAL ROLE mothersden_app;
DO $$ BEGIN
  IF accept_due_deliveries()<>1 THEN RAISE EXCEPTION 'missed deadline'; END IF;
  IF accept_due_deliveries()<>0 THEN RAISE EXCEPTION 'accepted twice'; END IF;
END $$;
SET LOCAL md.scope='vendor';
DO $$ BEGIN
  IF (SELECT count(*) FROM notifications WHERE staff AND kind='order.auto_accepted')<>1
    THEN RAISE EXCEPTION 'chef feed missing or leaked'; END IF;
  UPDATE notifications SET seen=true WHERE staff AND kind='order.auto_accepted';
  IF NOT FOUND THEN RAISE EXCEPTION 'chef cannot mark as read'; END IF;
END $$;
RESET ROLE;
DO $$ BEGIN
  IF (SELECT count(DISTINCT recipient) FROM notifications WHERE staff AND kind='order.auto_accepted')<>2
    OR (SELECT count(*) FROM order_days WHERE auto_accepted_at IS NOT NULL AND status='accepted')<>1
    THEN RAISE EXCEPTION 'owner/chef notification or transition mismatch'; END IF;
END $$;
ROLLBACK;
