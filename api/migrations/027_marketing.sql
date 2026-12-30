CREATE TABLE marketing_posts (
 id uuid PRIMARY KEY,
 revision integer NOT NULL DEFAULT 1,
 author uuid NOT NULL REFERENCES users,
 brief text NOT NULL CHECK(length(brief) BETWEEN 1 AND 1000),
 channel text NOT NULL CHECK(channel IN ('facebook','whatsapp')),
 caption text NOT NULL CHECK(length(caption)<=400),
 destination text NOT NULL,
 image text NOT NULL DEFAULT '',
 review text NOT NULL DEFAULT '',
 source text NOT NULL,
 scheduled timestamptz,
 team_version bigint NOT NULL,
 state text NOT NULL DEFAULT 'review' CHECK(state IN ('review','sending','published','uncertain','handoff','archived')),
 receipt text NOT NULL DEFAULT '',
 updated timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX marketing_due ON marketing_posts(scheduled) WHERE state='review';
CREATE TABLE marketing_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 post uuid NOT NULL REFERENCES marketing_posts,
 revision integer NOT NULL,
 actor uuid NOT NULL REFERENCES users,
 action text NOT NULL CHECK(action IN ('save','approve','comment','changes','handoff','publish','archive')),
 comment text NOT NULL,
 created timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX marketing_history ON marketing_events(post,revision);
CREATE UNIQUE INDEX marketing_vote ON marketing_events(post,revision,actor) WHERE action='approve';
ALTER TABLE marketing_posts ENABLE ROW LEVEL SECURITY;
ALTER TABLE marketing_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY owner_posts ON marketing_posts USING(md_vendor()) WITH CHECK(md_vendor());
CREATE POLICY owner_events ON marketing_events FOR SELECT USING(md_vendor());
CREATE POLICY add_event ON marketing_events FOR INSERT WITH CHECK(md_vendor() AND actor=md_actor());

-- Recheck the allowlist at dispatch, including invited owners who have not signed in yet.
CREATE FUNCTION marketing_ready(target uuid) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
 SELECT EXISTS(SELECT FROM marketing_posts p WHERE p.id=target AND p.state='review' AND p.caption<>''
   AND (md_vendor() OR current_setting('md.scope',true)='marketing')
   AND p.team_version=(SELECT coalesce(max(id),0) FROM role_changes)
   AND EXISTS(SELECT FROM admin_emails)
   AND NOT EXISTS(SELECT FROM marketing_events e WHERE e.post=p.id AND e.revision=p.revision AND e.action='changes')
   AND NOT EXISTS(SELECT FROM admin_emails a WHERE NOT EXISTS(
     SELECT FROM marketing_events e JOIN users u ON u.id=e.actor
     WHERE e.post=p.id AND e.revision=p.revision AND e.action='approve' AND u.email=a.email)))
$$;
REVOKE ALL ON FUNCTION marketing_ready(uuid) FROM PUBLIC;

CREATE FUNCTION marketing_claim(fb text,wa text) RETURNS TABLE(post_id uuid,channel_name text,body text,asset text)
 LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF current_setting('md.scope',true) IS DISTINCT FROM 'marketing' THEN RETURN; END IF;
 PERFORM pg_advisory_xact_lock(124908,13);
 RETURN QUERY
 WITH candidate AS (
   SELECT p.id FROM marketing_posts p WHERE p.scheduled BETWEEN now()-interval '15 minutes' AND now()
    AND p.state='review' AND p.destination<>'' AND p.destination=CASE p.channel WHEN 'facebook' THEN fb ELSE wa END
    AND marketing_ready(p.id) ORDER BY p.scheduled LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE marketing_posts p SET state='sending',updated=clock_timestamp()
 FROM candidate c WHERE p.id=c.id AND p.state='review'
 RETURNING p.id,p.channel,p.caption,p.image;
END $$;
REVOKE ALL ON FUNCTION marketing_claim(text,text) FROM PUBLIC;
CREATE FUNCTION marketing_finish(target uuid,remote_id text) RETURNS void LANGUAGE sql SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
 UPDATE marketing_posts SET state=CASE WHEN remote_id='' THEN 'uncertain' ELSE 'published' END,
   receipt=remote_id,updated=clock_timestamp()
 WHERE id=target AND state='sending' AND current_setting('md.scope',true)='marketing'
$$;
REVOKE ALL ON FUNCTION marketing_finish(uuid,text) FROM PUBLIC;

CREATE TABLE marketing_grants (
 actor uuid NOT NULL REFERENCES users,
 client text NOT NULL CHECK(client IN ('claude','chatgpt')),
 callback text NOT NULL,
 challenge text NOT NULL,
 code_hash bytea UNIQUE,
 token_hash bytea UNIQUE,
 submissions bytea[] NOT NULL DEFAULT '{}',
 expires timestamptz NOT NULL,
 PRIMARY KEY(actor,client)
);
ALTER TABLE marketing_grants ENABLE ROW LEVEL SECURITY;
CREATE POLICY personal_grant ON marketing_grants USING(md_vendor() AND actor=md_actor())
 WITH CHECK(md_vendor() AND actor=md_actor());
CREATE FUNCTION marketing_exchange(app text,redirect_to text,code_digest bytea,proof text,bearer bytea)
 RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
 WITH exchanged AS (
  UPDATE marketing_grants g SET code_hash=NULL,token_hash=bearer,expires=now()+interval '8 hours'
  WHERE client=app AND callback=redirect_to AND code_hash=code_digest AND challenge=proof AND expires>now()
  AND EXISTS(SELECT FROM users u JOIN admin_emails a USING(email) WHERE u.id=g.actor) RETURNING 1
 ) SELECT EXISTS(SELECT FROM exchanged)
$$;
CREATE FUNCTION marketing_principal(bearer bytea) RETURNS TABLE(actor_id uuid,mail text,app text,redirect_to text)
 LANGUAGE sql STABLE SECURITY DEFINER SET search_path FROM CURRENT AS $$
 SELECT u.id,u.email,g.client,g.callback FROM marketing_grants g JOIN users u ON u.id=g.actor JOIN admin_emails a USING(email)
 WHERE g.token_hash=bearer AND g.expires>now()
$$;
REVOKE ALL ON FUNCTION marketing_exchange(text,text,bytea,text,bytea),marketing_principal(bytea) FROM PUBLIC;

-- Reinviting a former owner must not restore an old assistant connection.
CREATE FUNCTION marketing_revoke_owner() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
BEGIN
 DELETE FROM marketing_grants WHERE actor IN (SELECT id FROM users WHERE email=OLD.email);
 RETURN OLD;
END $$;
REVOKE ALL ON FUNCTION marketing_revoke_owner() FROM PUBLIC;
CREATE TRIGGER revoke_marketing_access AFTER DELETE ON admin_emails
 FOR EACH ROW EXECUTE FUNCTION marketing_revoke_owner();

CREATE TABLE meal_subscriptions (
 actor uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
 interest text NOT NULL CHECK(interest IN ('solo','two','student','group')),
 consented_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE meal_subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_subscription ON meal_subscriptions
 USING(actor=md_actor() AND current_setting('md.scope',true)='customer'
 AND EXISTS(SELECT FROM users WHERE id=md_actor() AND email=current_setting('md.email',true)));
CREATE POLICY review_subscriptions ON meal_subscriptions FOR SELECT USING(md_vendor());
