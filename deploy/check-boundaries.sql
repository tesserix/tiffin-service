-- Hosted disposable database only. Exercise real runtime privileges.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL timezone='Australia/Melbourne';
INSERT INTO users(id,email) VALUES
 ('00000000-0000-0000-0000-000000000001','customer@example.test'),
 ('00000000-0000-0000-0000-000000000002','driver@example.test'),
 ('00000000-0000-0000-0000-000000000003','owner@example.test');
INSERT INTO addresses(user_id,line1,suburb,postcode,lat,lng,distance_km,route_points,route_checked_at)
 SELECT id,'fixture','fixture','3000',-37,144,6,ARRAY[-37,144,-37,144],now() FROM users;
INSERT INTO driver_emails VALUES ('driver@example.test');
INSERT INTO items(name,kind,price_cents) VALUES ('Fixture','item',100);
INSERT INTO orders(id,user_id,payment_method,owed_applied_cents)
 SELECT id,id,'cod',250 FROM users WHERE email='customer@example.test';
INSERT INTO order_days(order_id,day,deliver_at,items_cents,delivery_fee_cents,total_cents,address_text,distance_km,status)
 SELECT id,current_date+n,now(),100,0,100,'fixture',1,
 CASE WHEN n=0 THEN 'placed' ELSE 'ready' END FROM orders CROSS JOIN (VALUES (0),(1),(20)) days(n);
INSERT INTO users(id,email) VALUES ('00000000-0000-0000-0000-000000000004','reviewer@example.test');
INSERT INTO admin_emails VALUES ('reviewer@example.test');
SET LOCAL ROLE mothersden_app;
DO $$ BEGIN
 IF EXISTS (SELECT FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r'
   AND has_table_privilege(current_user,oid,'INSERT,UPDATE,DELETE') AND NOT relrowsecurity)
 THEN RAISE EXCEPTION 'writable table without RLS'; END IF;
END $$;
SET LOCAL md.scope='customer';
SET LOCAL md.actor='00000000-0000-0000-0000-000000000001';
SET LOCAL md.email='driver@example.test';
DO $$ BEGIN
 IF EXISTS(SELECT FROM addresses) OR EXISTS(SELECT FROM orders) OR EXISTS(SELECT FROM order_days) OR EXISTS(SELECT FROM notifications)
 THEN RAISE EXCEPTION 'identity mismatch gave access'; END IF;
END $$;
SET LOCAL md.email='customer@example.test';
DO $$ BEGIN
 IF (SELECT count(*) FROM order_days)<>3 OR NOT EXISTS(SELECT FROM items)
 THEN RAISE EXCEPTION 'customer reads failed'; END IF;
 IF (SELECT count(*) FROM addresses)<>1 THEN RAISE EXCEPTION 'foreign address visible'; END IF;
 UPDATE addresses SET route_checked_at=now() WHERE user_id<>md_actor();
 IF FOUND THEN RAISE EXCEPTION 'foreign route overwritten'; END IF;
 UPDATE items SET price_cents=1;
 IF FOUND THEN RAISE EXCEPTION 'customer changed pricing'; END IF;
 BEGIN
   INSERT INTO settings(key,value) VALUES ('fixture','{}');
   RAISE EXCEPTION 'customer wrote settings';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END $$;
INSERT INTO expense_requests(actor,request_id,day,kind,label,unit,milli,cents,note)
VALUES(md_actor(),gen_random_uuid(),current_date,'expense','Fuel','',0,1200,'');
DO $$ BEGIN
 UPDATE expense_requests SET status='approved',reviewer=md_actor();
 IF FOUND THEN RAISE EXCEPTION 'customer approved an expense'; END IF;
END $$;
SET LOCAL md.scope='fulfilment';
SET LOCAL md.actor='00000000-0000-0000-0000-000000000002';
SET LOCAL md.email='driver@example.test';
DO $$ BEGIN
 IF EXISTS(SELECT FROM expense_requests) THEN RAISE EXCEPTION 'foreign expense visible'; END IF;
 IF (SELECT count(*) FROM order_days)<>1 OR
    (SELECT collect_cents FROM day_collections) IS DISTINCT FROM 100
 THEN RAISE EXCEPTION 'sibling day visible or carried fee charged twice'; END IF;
 UPDATE order_days SET status='out_for_delivery' WHERE day<>current_date+1;
 IF FOUND THEN RAISE EXCEPTION 'worker updated hidden day'; END IF;
 UPDATE order_days SET status='out_for_delivery' WHERE day=current_date+1;
 IF NOT FOUND THEN RAISE EXCEPTION 'driver cannot dispatch'; END IF;
END $$;
SET LOCAL md.scope='vendor';
SET LOCAL md.actor='00000000-0000-0000-0000-000000000003';
SET LOCAL md.email='owner@example.test';
INSERT INTO marketing_audit(actor,source,result) VALUES(md_actor(),'owner','accepted');
UPDATE marketing_audit SET lease=NULL WHERE actor=md_actor();
SELECT marketing_sessions();
SELECT marketing_revoke_all();
UPDATE marketing_controls SET publishing_off=true;
DO $$ BEGIN
 UPDATE expense_requests SET status='declined',reviewer=md_actor();
 IF NOT FOUND THEN RAISE EXCEPTION 'owner cannot review expenses'; END IF;
 UPDATE items SET price_cents=200;
 IF NOT FOUND THEN RAISE EXCEPTION 'owner cannot change pricing'; END IF;
END $$;
INSERT INTO inventory_entries(id,actor,day,kind,label,unit,milli,cents,note,payer_id)
 VALUES(md_actor(),md_actor(),current_date,'expense','Fuel','',0,1200,'',md_actor());
INSERT INTO expense_splits(entry_id,revision,actor,payer_id,shares)
 VALUES(md_actor(),1,md_actor(),md_actor(),jsonb_build_object(md_actor(),600,'00000000-0000-0000-0000-000000000001',600));
INSERT INTO expense_settlements(id,actor,sender,recipient,cents)
 VALUES(gen_random_uuid(),md_actor(),'00000000-0000-0000-0000-000000000001',md_actor(),100);
INSERT INTO marketing_posts(id,author,brief,channel,caption,destination,source,scheduled,team_version)
 VALUES(md_actor(),md_actor(),'Lunch','facebook','Lunch menu','123','owner',now(),(SELECT coalesce(max(id),0) FROM role_changes));
DO $$ BEGIN
 IF marketing_ready(md_actor()) THEN RAISE EXCEPTION 'unapproved post'; END IF;
END $$;
INSERT INTO marketing_events(post,revision,actor,action,comment) VALUES(md_actor(),1,md_actor(),'approve','');
DO $$ BEGIN
 IF marketing_ready(md_actor()) THEN RAISE EXCEPTION 'author alone cannot approve'; END IF;
END $$;
SET LOCAL md.actor='00000000-0000-0000-0000-000000000004';
SET LOCAL md.email='reviewer@example.test';
INSERT INTO marketing_events(post,revision,actor,action,comment)
 VALUES('00000000-0000-0000-0000-000000000003',1,md_actor(),'approve','');
SET LOCAL md.actor='00000000-0000-0000-0000-000000000003';
SET LOCAL md.email='owner@example.test';
DO $$ BEGIN
 IF NOT marketing_ready(md_actor()) OR EXISTS(SELECT FROM marketing_claim('123',''))
 THEN RAISE EXCEPTION 'approval or worker boundary'; END IF;
END $$;
INSERT INTO secrets(name,ciphertext) VALUES ('marketing_facebook','fixture'),('unrelated','fixture');
SET LOCAL md.scope='marketing';
DO $$ BEGIN
 IF EXISTS(SELECT FROM marketing_take('00000000-0000-0000-0000-000000000003',1,'123',''))
 OR EXISTS(SELECT FROM marketing_audit) OR EXISTS(SELECT FROM marketing_controls)
 THEN RAISE EXCEPTION 'worker ignored publishing stop or saw private audit'; END IF;
END $$;
SET LOCAL md.scope='vendor';
UPDATE marketing_controls SET publishing_off=false;
SET LOCAL md.scope='marketing';
DO $$ BEGIN
 IF (SELECT count(*) FROM secrets)<>1 OR NOT EXISTS(SELECT FROM secrets WHERE name='marketing_facebook')
 THEN RAISE EXCEPTION 'worker secret scope'; END IF;
 UPDATE secrets SET ciphertext='changed';
 IF FOUND THEN RAISE EXCEPTION 'worker secret write'; END IF;
END $$;
DO $$
DECLARE candidate uuid;
BEGIN
 IF md_actor() IS NOT NULL THEN RAISE EXCEPTION 'worker inherited actor'; END IF;
 SELECT post_id INTO STRICT candidate FROM marketing_due_jobs('123','');
 IF EXISTS(SELECT FROM marketing_due_jobs('456','')) OR (SELECT count(*) FROM marketing_due_jobs('123',''))<>1
 THEN RAISE EXCEPTION 'wrong workflow candidates'; END IF;
 IF EXISTS(SELECT FROM marketing_take(candidate,2,'123',''))
 OR EXISTS(SELECT FROM marketing_take(candidate,1,'456',''))
 OR (SELECT count(*) FROM marketing_take(candidate,1,'123',''))<>1
 THEN RAISE EXCEPTION 'scheduled destination'; END IF;
 IF EXISTS(SELECT FROM marketing_take(candidate,1,'123','')) THEN RAISE EXCEPTION 'duplicate claim'; END IF;
 PERFORM marketing_finish('00000000-0000-0000-0000-000000000003','receipt');
END $$;
SET LOCAL md.scope='customer';
SET LOCAL md.actor='00000000-0000-0000-0000-000000000001';
SET LOCAL md.email='customer@example.test';
DO $$ BEGIN
 IF EXISTS(SELECT FROM secrets) THEN RAISE EXCEPTION 'customer read secrets'; END IF;
 IF EXISTS(SELECT FROM marketing_posts) OR EXISTS(SELECT FROM marketing_events) THEN RAISE EXCEPTION 'customer can read campaigns'; END IF;
 IF EXISTS(SELECT FROM expense_allocations) OR EXISTS(SELECT FROM expense_balances)
    OR EXISTS(SELECT FROM expense_splits) OR EXISTS(SELECT FROM expense_settlements)
 THEN RAISE EXCEPTION 'customer can read shared finances'; END IF;
 IF (SELECT balance FROM personal_expense_balance()) IS DISTINCT FROM -500
 THEN RAISE EXCEPTION 'wrong personal balance'; END IF;
END $$;
INSERT INTO meal_subscriptions(actor,interest) VALUES(md_actor(),'solo');
SET LOCAL md.actor='00000000-0000-0000-0000-000000000002';
SET LOCAL md.email='driver@example.test';
DO $$ BEGIN
 IF EXISTS(SELECT FROM meal_subscriptions) THEN RAISE EXCEPTION 'foreign subscription visible'; END IF;
END $$;
SET LOCAL md.scope='vendor';
SET LOCAL md.actor='00000000-0000-0000-0000-000000000003';
SET LOCAL md.email='owner@example.test';
DO $$ BEGIN
 IF (SELECT count(*) FROM meal_subscriptions)<>1 THEN RAISE EXCEPTION 'owner cannot see sign-ups'; END IF;
 DELETE FROM meal_subscriptions;
 IF FOUND THEN RAISE EXCEPTION 'owner changed customer consent'; END IF;
END $$;
ROLLBACK;
