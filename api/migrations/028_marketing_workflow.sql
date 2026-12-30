-- Only opaque identifiers cross the Step Functions boundary.
CREATE FUNCTION marketing_due_jobs(fb text,wa text) RETURNS TABLE(post_id uuid,rev integer)
 LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF current_setting('md.scope',true) IS DISTINCT FROM 'marketing' THEN RETURN; END IF;
 -- The publishing Lambda times out after 25 seconds. Never requeue a lost receipt.
 UPDATE marketing_posts SET state='uncertain',updated=clock_timestamp()
 WHERE state='sending' AND updated<now()-interval '2 minutes';
 RETURN QUERY SELECT p.id,p.revision FROM marketing_posts p
 WHERE p.scheduled BETWEEN now()-interval '15 minutes' AND now() AND p.state='review'
 AND p.destination<>'' AND p.destination=CASE p.channel WHEN 'facebook' THEN fb ELSE wa END
 AND marketing_ready(p.id) ORDER BY p.scheduled,p.id LIMIT 10;
END $$;

CREATE FUNCTION marketing_take(target uuid,version_no integer,fb text,wa text)
 RETURNS TABLE(post_id uuid,channel_name text,body text,asset text)
 LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
 IF current_setting('md.scope',true) IS DISTINCT FROM 'marketing' THEN RETURN; END IF;
 PERFORM pg_advisory_xact_lock(124908,13);
 RETURN QUERY UPDATE marketing_posts p SET state='sending',updated=clock_timestamp()
 WHERE p.id=target AND p.revision=version_no AND p.state='review'
 AND p.scheduled BETWEEN now()-interval '15 minutes' AND now()
 AND p.destination<>'' AND p.destination=CASE p.channel WHEN 'facebook' THEN fb ELSE wa END
 AND marketing_ready(p.id)
 RETURNING p.id,p.channel,p.caption,p.image;
END $$;
REVOKE ALL ON FUNCTION marketing_due_jobs(text,text),marketing_take(uuid,integer,text,text) FROM PUBLIC;
