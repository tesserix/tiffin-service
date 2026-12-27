ALTER TABLE reviews
 ADD COLUMN chef_rating integer CHECK (chef_rating BETWEEN 1 AND 5),
 ADD COLUMN shared boolean NOT NULL DEFAULT false,
 ADD COLUMN hidden boolean NOT NULL DEFAULT false,
 ADD COLUMN guest_code uuid NOT NULL DEFAULT gen_random_uuid();
CREATE INDEX shared_reviews ON reviews(created_at DESC,id) WHERE shared AND NOT hidden;
CREATE TABLE review_replies (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 review_id uuid NOT NULL REFERENCES reviews,
 actor uuid NOT NULL REFERENCES users,
 message text NOT NULL CHECK (length(trim(message)) BETWEEN 1 AND 1000 AND octet_length(message)<=2400),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CONSTRAINT one_reply UNIQUE(review_id,actor,message)
);
CREATE INDEX replies_by_review ON review_replies(review_id,created_at);
ALTER TABLE review_replies ENABLE ROW LEVEL SECURITY;
CREATE VIEW review_public WITH (security_barrier=true) AS
 SELECT r.id,r.created_at AS posted,'Guest ••• '||upper(left(r.guest_code::text,8)) AS alias,i.name AS dish,
 r.rating,r.chef_rating,r.comment, date_trunc('month',r.created_at AT TIME ZONE 'Australia/Melbourne')::date AS month,
 coalesce((SELECT jsonb_agg(jsonb_build_object('author','Mother’s Den Kitchen','message',p.message)
   ORDER BY p.created_at,p.id) FROM review_replies p WHERE p.review_id=r.id),'[]'::jsonb) AS replies
 FROM reviews r JOIN items i ON i.id=r.item_id JOIN order_days d ON d.id=r.order_day_id
 JOIN orders o ON o.id=d.order_id AND o.user_id=r.user_id
 WHERE r.shared AND NOT r.hidden AND d.status='delivered'
 AND EXISTS(SELECT FROM order_lines l WHERE l.order_day_id=d.id AND l.item_id=r.item_id);
CREATE POLICY staff ON review_replies FOR INSERT WITH CHECK
 (actor=md_actor() AND (md_vendor() OR md_worker('chef'))
  AND EXISTS(SELECT FROM review_public WHERE id=review_id));
