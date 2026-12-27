ALTER TABLE portion_rules ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0);
ALTER TABLE portion_rules ENABLE ROW LEVEL SECURITY;
CREATE POLICY portion_read ON portion_rules FOR SELECT USING (true);
CREATE POLICY portion_edit ON portion_rules FOR UPDATE
  USING (md_vendor() OR md_worker('chef'))
  WITH CHECK (md_vendor() OR md_worker('chef'));

-- The runtime can only update count and amount. The trigger owns revisions
-- and writes one immutable record per changed size, in the same transaction.
CREATE TABLE portion_changes (
  profile text NOT NULL,
  size text NOT NULL,
  revision bigint NOT NULL,
  actor uuid REFERENCES users(id) ON DELETE RESTRICT,
  old_pieces integer NOT NULL,
  pieces integer NOT NULL,
  old_amount integer,
  amount integer,
  changed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile,size,revision),
  FOREIGN KEY (profile,size) REFERENCES portion_rules(profile,size) ON DELETE RESTRICT
);
CREATE INDEX portion_changes_actor ON portion_changes(actor,changed_at);
CREATE FUNCTION audit_portion_edit() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  IF (NEW.pieces,NEW.amount) IS NOT DISTINCT FROM (OLD.pieces,OLD.amount) THEN
    RETURN NEW;
  END IF;
  NEW.revision := OLD.revision+1;
  NEW.updated_at := now();
  INSERT INTO portion_changes(profile,size,revision,actor,old_pieces,pieces,old_amount,amount)
  VALUES (OLD.profile,OLD.size,NEW.revision,md_actor(),OLD.pieces,NEW.pieces,OLD.amount,NEW.amount);
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION audit_portion_edit() FROM PUBLIC;
CREATE TRIGGER record_portion_change BEFORE UPDATE OF pieces,amount ON portion_rules
FOR EACH ROW EXECUTE FUNCTION audit_portion_edit();
