-- A portion is per serving. Changing a rule never changes a price or cart quantity.
CREATE TABLE portion_rules (
  profile text NOT NULL,
  size text NOT NULL CHECK (size IN ('small','medium','large')),
  pieces integer NOT NULL CHECK (pieces > 0),
  piece_unit text NOT NULL CHECK (btrim(piece_unit) <> ''),
  amount integer CHECK (amount > 0),
  measure text CHECK (measure IN ('ml','g')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile, size),
  CHECK ((amount IS NULL) = (measure IS NULL))
);

INSERT INTO portion_rules(profile,size,pieces,piece_unit,amount,measure) VALUES
  ('chicken','small',2,'chicken piece',250,'ml'),
  ('chicken','medium',3,'chicken piece',500,'ml'),
  ('chicken','large',5,'chicken piece',750,'ml'),
  ('goat','small',2,'goat piece',250,'ml'),
  ('goat','medium',3,'goat piece',500,'ml'),
  ('goat','large',5,'goat piece',750,'ml'),
  ('egg','small',2,'egg',NULL,NULL),
  ('egg','medium',3,'egg',NULL,NULL),
  ('egg','large',5,'egg',NULL,NULL),
  ('fish','small',1,'fish piece',250,'ml'),
  ('fish','medium',3,'fish piece',500,'ml'),
  ('fish','large',4,'fish piece',750,'ml'),
  ('chicken_biryani','small',2,'chicken piece',350,'g'),
  ('chicken_biryani','medium',3,'chicken piece',500,'g'),
  ('chicken_biryani','large',4,'chicken piece',650,'g'),
  ('goat_biryani','small',2,'goat piece',350,'g'),
  ('goat_biryani','medium',3,'goat piece',500,'g'),
  ('goat_biryani','large',4,'goat piece',650,'g');

-- Match legacy catalogue titles once. Standalone items have a fixed size.
-- Thalis inherit their selected size, including after an owner edits prices.
CREATE TABLE portion_catalogue (
  id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  title text NOT NULL,
  dish text NOT NULL,
  profile text NOT NULL,
  fixed_size text,
  FOREIGN KEY (profile,fixed_size) REFERENCES portion_rules(profile,size) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX portion_title ON portion_catalogue (lower(title));

WITH dishes(dish,profile) AS (
  VALUES ('Chicken Curry','chicken'), ('Chicken Kasha','chicken'),
    ('Chicken Masala','chicken'), ('Goat Curry','goat'), ('Special Goat Curry','goat'),
    ('Egg Curry','egg'), ('Egg Masala','egg'), ('Fish Curry','fish')
  UNION ALL
  SELECT meat || style || spelling, lower(meat) || '_biryani'
  FROM (VALUES ('Chicken'),('Goat')) AS m(meat)
  CROSS JOIN (VALUES (' '),(' Dum ')) AS d(style)
  CROSS JOIN (VALUES ('Biryani'),('Biriyani'),('Biriani')) AS b(spelling)
)
INSERT INTO portion_catalogue(title,dish,profile,fixed_size)
SELECT dish || ' · ' || coalesce(r.amount || ' ' || r.measure, legacy.title), dish, profile, r.size
FROM dishes JOIN portion_rules r USING (profile)
JOIN (VALUES ('small','2 eggs'),('medium','4 eggs'),('large','6 eggs')) AS legacy(size,title) ON legacy.size=r.size
UNION ALL
SELECT dish || ' · ' || r.pieces || ' ' || r.piece_unit || 's', dish, profile, r.size
FROM dishes JOIN portion_rules r USING (profile)
WHERE r.amount IS NULL AND r.size <> 'small'
UNION ALL
SELECT dish || suffix, dish, profile, NULL
FROM dishes CROSS JOIN (VALUES (' Thali'),(' Mixed Thali')) AS t(suffix);

ALTER TABLE items ADD COLUMN portion_id integer REFERENCES portion_catalogue(id) ON DELETE RESTRICT;
UPDATE items i SET portion_id=c.id FROM portion_catalogue c
WHERE lower(i.name)=lower(c.title) AND (i.kind='thali')=(c.fixed_size IS NULL);

-- Resolve a new dish from the catalogue without parsing food names at checkout.
CREATE FUNCTION link_menu_portion() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND (NEW.name,NEW.kind) IS DISTINCT FROM (OLD.name,OLD.kind) THEN
    NEW.portion_id := NULL;
  END IF;
  IF NEW.portion_id IS NULL THEN
    SELECT id INTO NEW.portion_id FROM portion_catalogue
    WHERE lower(title)=lower(NEW.name) AND (NEW.kind='thali')=(fixed_size IS NULL);
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER link_menu_portion BEFORE INSERT OR UPDATE OF name,kind ON items
FOR EACH ROW EXECUTE FUNCTION link_menu_portion();

CREATE VIEW menu_portions WITH (security_invoker=true) AS
SELECT i.id AS item_id, c.fixed_size IS NULL AS sized,
       r.size, c.profile, c.dish,
       CASE WHEN c.fixed_size IS NULL THEN i.name
            ELSE c.dish || ' · ' || coalesce(r.amount || ' ' || r.measure, p.description) END AS display_name,
       CASE WHEN c.fixed_size IS NOT NULL AND r.amount IS NULL THEN '' ELSE p.description END AS label,
       r.amount IS NULL AS counted
FROM items i JOIN portion_catalogue c ON c.id=i.portion_id
JOIN portion_rules r ON r.profile=c.profile AND (c.fixed_size IS NULL OR c.fixed_size=r.size)
CROSS JOIN LATERAL (SELECT r.pieces || ' ' || r.piece_unit ||
  CASE WHEN r.pieces=1 THEN '' ELSE 's' END AS description) p;
