ALTER TABLE marketing_posts
 DROP CONSTRAINT marketing_posts_caption_check,
 ADD CONSTRAINT marketing_posts_caption_check CHECK(length(caption)<=3000),
 ADD COLUMN export_id text NOT NULL DEFAULT '',
 ADD COLUMN exported boolean NOT NULL DEFAULT false;
