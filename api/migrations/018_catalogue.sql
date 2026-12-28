ALTER TABLE items ADD COLUMN archived_at timestamptz;
ALTER TABLE items ADD CONSTRAINT archived_items_off_sale CHECK (archived_at IS NULL OR NOT active);

CREATE TABLE item_recipes (
  item_id uuid PRIMARY KEY REFERENCES items(id) ON DELETE RESTRICT,
  servings integer NOT NULL CHECK (servings BETWEEN 1 AND 10000),
  ingredients text NOT NULL CHECK (length(btrim(ingredients)) BETWEEN 1 AND 8000),
  steps text NOT NULL CHECK (length(btrim(steps)) BETWEEN 1 AND 16000),
  notes text NOT NULL CHECK (length(notes) <= 4000),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  updated_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recipe_editor ON item_recipes(updated_by);
ALTER TABLE item_recipes ENABLE ROW LEVEL SECURITY;
CREATE POLICY recipe_read ON item_recipes FOR SELECT USING (md_vendor() OR md_worker('chef'));
CREATE POLICY recipe_create ON item_recipes FOR INSERT WITH CHECK (md_vendor() AND updated_by=md_actor());
CREATE POLICY recipe_edit ON item_recipes FOR UPDATE USING (md_vendor())
  WITH CHECK (md_vendor() AND updated_by=md_actor());
