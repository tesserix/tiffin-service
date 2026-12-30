-- The current revision author must explicitly vote alongside another owner.
CREATE OR REPLACE FUNCTION marketing_ready(target uuid) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
 SET search_path FROM CURRENT AS $$
 SELECT EXISTS(SELECT FROM marketing_posts p WHERE p.id=target AND p.state='review' AND p.caption<>''
   AND (md_vendor() OR current_setting('md.scope',true)='marketing')
   AND p.team_version=(SELECT coalesce(max(id),0) FROM role_changes)
   AND EXISTS(SELECT FROM admin_emails)
   AND NOT EXISTS(SELECT FROM marketing_events e WHERE e.post=p.id AND e.revision=p.revision AND e.action='changes')
   AND EXISTS(
     SELECT FROM marketing_events e JOIN users u ON u.id=e.actor
     JOIN admin_emails a ON a.email=u.email
     WHERE e.post=p.id AND e.revision=p.revision AND e.action='approve'
     HAVING bool_or(e.actor=p.author) AND count(DISTINCT e.actor)>=2))
$$;
REVOKE ALL ON FUNCTION marketing_ready(uuid) FROM PUBLIC;
