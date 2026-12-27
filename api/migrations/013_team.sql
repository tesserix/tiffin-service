CREATE TABLE driver_emails (email text PRIMARY KEY);
ALTER TABLE driver_emails ENABLE ROW LEVEL SECURITY;
CREATE POLICY self ON driver_emails FOR SELECT USING (email=current_setting('md.email',true));
CREATE TABLE role_changes (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor uuid NOT NULL REFERENCES users,
 target_id uuid NOT NULL,
 owner_access boolean NOT NULL,
 chef_access boolean NOT NULL,
 driver_access boolean NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE role_changes ENABLE ROW LEVEL SECURITY;
CREATE POLICY owners ON role_changes FOR SELECT USING (md_vendor());
CREATE TABLE team_identities (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), email text UNIQUE NOT NULL);
ALTER TABLE team_identities ENABLE ROW LEVEL SECURITY;
CREATE POLICY owners ON team_identities FOR SELECT USING (md_vendor());

CREATE VIEW team_members WITH (security_barrier=true) AS
 SELECT e.email, a.email IS NOT NULL AS owner, c.email IS NOT NULL AS chef, d.email IS NOT NULL AS driver
 FROM (SELECT email FROM admin_emails UNION SELECT email FROM chef_emails UNION SELECT email FROM driver_emails) e
 LEFT JOIN admin_emails a USING(email) LEFT JOIN chef_emails c USING(email) LEFT JOIN driver_emails d USING(email)
 WHERE md_vendor();

CREATE FUNCTION set_team_member(target text, own boolean, cook boolean, drive boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
DECLARE ref uuid;
BEGIN
 PERFORM pg_advisory_xact_lock(124908,13);
 IF md_vendor() IS NOT TRUE OR target=current_setting('md.email',true) OR target<>lower(trim(target))
    OR length(target)>254 OR target NOT LIKE '%@%.%' THEN RETURN false; END IF;
 INSERT INTO team_identities(email) VALUES(target) ON CONFLICT DO NOTHING;
 SELECT id INTO STRICT ref FROM team_identities WHERE email=target;
 IF own THEN INSERT INTO admin_emails VALUES(target) ON CONFLICT DO NOTHING;
 ELSE DELETE FROM admin_emails WHERE email=target; END IF;
 IF cook THEN INSERT INTO chef_emails VALUES(target) ON CONFLICT DO NOTHING;
 ELSE DELETE FROM chef_emails WHERE email=target; END IF;
 IF drive THEN INSERT INTO driver_emails VALUES(target) ON CONFLICT DO NOTHING;
 ELSE DELETE FROM driver_emails WHERE email=target; END IF;
 INSERT INTO role_changes(actor,target_id,owner_access,chef_access,driver_access)
 VALUES(md_actor(),ref,own,cook,drive);
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION set_team_member(text,boolean,boolean,boolean) FROM PUBLIC;

-- Only fulfilment routes set this scope. A role alone never gives a customer session access.
CREATE FUNCTION md_worker(job text) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
 SELECT current_setting('md.scope',true)='fulfilment' AND EXISTS(
  SELECT FROM users u WHERE u.id=md_actor() AND u.email=current_setting('md.email',true) AND
   ((job IN ('chef','either') AND EXISTS(SELECT FROM chef_emails WHERE email=u.email)) OR
    (job IN ('driver','either') AND EXISTS(SELECT FROM driver_emails WHERE email=u.email))))
$$;
CREATE FUNCTION md_work_order(target uuid) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
 SELECT md_worker('either') AND EXISTS(SELECT FROM order_days d WHERE d.order_id=target
 AND d.day BETWEEN (now() AT TIME ZONE 'Australia/Melbourne')::date-1 AND (now() AT TIME ZONE 'Australia/Melbourne')::date+14
 AND ((md_worker('chef') AND d.status<>'cancelled') OR (md_worker('driver') AND d.status IN ('ready','out_for_delivery','delivered'))))
$$;
CREATE POLICY team_orders ON orders FOR SELECT USING (md_work_order(id));
CREATE POLICY team_users ON users FOR SELECT USING (md_worker('either') AND
 (EXISTS(SELECT FROM orders WHERE orders.user_id=users.id) OR EXISTS(SELECT FROM kitchen_events WHERE actor=users.id)));
CREATE POLICY lock_for_points ON users FOR UPDATE USING (md_worker('driver')) WITH CHECK(false);
CREATE POLICY work_status ON order_days FOR UPDATE USING (md_worker('either'))
 WITH CHECK ((md_worker('chef') AND status IN ('accepted','preparing','ready'))
 OR (md_worker('driver') AND status IN ('out_for_delivery','delivered')));
CREATE POLICY team_history ON kitchen_events FOR SELECT USING (md_worker('either'));
CREATE POLICY team_log ON kitchen_events FOR INSERT WITH CHECK (actor=md_actor() AND md_worker('either'));
CREATE POLICY team_access ON pii_access FOR INSERT WITH CHECK
 (admin_user_id=md_actor() AND subject_kind='order_day' AND md_worker('either'));
CREATE POLICY points_read ON points_ledger FOR SELECT USING (md_worker('driver') AND reason='earn');
CREATE POLICY points_earn ON points_ledger FOR INSERT WITH CHECK (md_worker('driver') AND reason='earn'
 AND EXISTS(SELECT FROM order_days d JOIN orders o ON d.order_id=o.id
 WHERE d.id=order_day_id AND d.status='delivered' AND o.user_id=points_ledger.user_id));
