CREATE TABLE marketing_controls (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 paused boolean NOT NULL DEFAULT false,
 assistants_off boolean NOT NULL DEFAULT false,
 publishing_off boolean NOT NULL DEFAULT false,
 review_only boolean NOT NULL DEFAULT false
);
INSERT INTO marketing_controls DEFAULT VALUES;
ALTER TABLE marketing_controls ENABLE ROW LEVEL SECURITY;
CREATE POLICY owner_controls ON marketing_controls USING (md_vendor()) WITH CHECK (md_vendor());

-- No prompt, token, callback URL, email, or model output belongs in this ledger.
CREATE TABLE marketing_audit (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor uuid NOT NULL,
 source text NOT NULL CHECK (source IN ('owner','claude','chatgpt')),
 result text NOT NULL CHECK (result IN ('accepted','blocked_content','cooldown','minute_limit','owner_limit','workspace_limit',
 'busy','budget','unpriced','disabled','replay','pause','resume','block_assistants','allow_assistants','stop_publishing',
 'restore_publishing','review_only','allow_drafting','revoke_all','connected','disconnected','blocked_output')),
 cents integer NOT NULL DEFAULT 0 CHECK (cents BETWEEN 0 AND 500),
 created timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease timestamptz
);
CREATE INDEX marketing_audit_time ON marketing_audit(created);
CREATE INDEX marketing_audit_owner ON marketing_audit(actor,created);
ALTER TABLE marketing_audit ENABLE ROW LEVEL SECURITY;
CREATE POLICY audit_read ON marketing_audit FOR SELECT USING(md_vendor());
CREATE POLICY audit_add ON marketing_audit FOR INSERT WITH CHECK(md_vendor() AND actor=md_actor());
CREATE POLICY audit_finish ON marketing_audit FOR UPDATE USING(md_vendor() AND actor=md_actor()) WITH CHECK(lease IS NULL);

CREATE FUNCTION marketing_sessions() RETURNS jsonb LANGUAGE sql STABLE SECURITY DEFINER SET search_path FROM CURRENT AS $$
 SELECT coalesce(jsonb_agg(jsonb_build_object('name',u.name,'client',g.client,'expires',g.expires,
 'used',cardinality(g.submissions)) ORDER BY g.expires),'[]'::jsonb)
 FROM marketing_grants g JOIN users u ON u.id=g.actor
 WHERE md_vendor() AND g.token_hash IS NOT NULL AND g.expires>now()
$$;
CREATE FUNCTION marketing_revoke_all() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF md_vendor() IS NOT TRUE THEN RAISE EXCEPTION 'owner required'; END IF;
 DELETE FROM marketing_grants;
END $$;
REVOKE ALL ON FUNCTION marketing_sessions(),marketing_revoke_all() FROM PUBLIC;

CREATE FUNCTION marketing_grant_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_OP='DELETE' THEN
   INSERT INTO marketing_audit(actor,source,result) VALUES(OLD.actor,OLD.client,'disconnected');
   RETURN OLD;
 END IF;
 IF NOT EXISTS(SELECT FROM marketing_controls WHERE NOT paused AND NOT assistants_off FOR SHARE) THEN RETURN NULL; END IF;
 IF NEW.token_hash IS NOT NULL AND (TG_OP='INSERT' OR OLD.token_hash IS DISTINCT FROM NEW.token_hash) THEN
   INSERT INTO marketing_audit(actor,source,result) VALUES(NEW.actor,NEW.client,'connected');
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER marketing_guard_grants BEFORE INSERT OR UPDATE OF token_hash OR DELETE ON marketing_grants
 FOR EACH ROW EXECUTE FUNCTION marketing_grant_guard();

-- Check again when either the legacy or Step Functions dispatcher claims a post.
CREATE FUNCTION marketing_send_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF NOT EXISTS(SELECT FROM marketing_controls WHERE NOT paused AND NOT publishing_off AND NOT review_only FOR SHARE)
 THEN RETURN NULL; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER marketing_guard_send BEFORE UPDATE OF state ON marketing_posts
 FOR EACH ROW WHEN (NEW.state='sending') EXECUTE FUNCTION marketing_send_guard();
REVOKE ALL ON FUNCTION marketing_grant_guard(),marketing_send_guard() FROM PUBLIC;
