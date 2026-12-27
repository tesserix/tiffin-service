CREATE VIEW kitchen_lines WITH (security_invoker=true) AS
 SELECT id,order_day_id,name,qty FROM order_lines
 UNION ALL
 SELECT id,order_day_id,name || ' (reward)',qty FROM order_rewards;

CREATE TABLE kitchen_events (
 seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 day_id uuid NOT NULL REFERENCES order_days,
 line_id uuid,
 actor uuid NOT NULL REFERENCES users,
 action text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK ((line_id IS NULL AND action IN ('accepted','preparing','ready','out_for_delivery','delivered'))
 OR (line_id IS NOT NULL AND action IN ('claim','release','finish')))
);
CREATE INDEX kitchen_history ON kitchen_events(day_id,seq DESC);
CREATE INDEX kitchen_assignment ON kitchen_events(line_id,seq DESC);
ALTER TABLE kitchen_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY kitchen_read ON kitchen_events FOR SELECT USING (md_vendor());
CREATE POLICY kitchen_write ON kitchen_events FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());

CREATE TABLE inventory_entries (
 id uuid PRIMARY KEY,
 actor uuid NOT NULL REFERENCES users,
 day date NOT NULL,
 kind text NOT NULL,
 label text NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
 unit text NOT NULL,
 milli bigint NOT NULL CHECK (milli BETWEEN 0 AND 1000000000),
 cents integer NOT NULL CHECK (cents BETWEEN 0 AND 100000000),
 note text NOT NULL CHECK (length(note)<=400),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK ((kind='expense' AND unit='' AND milli=0 AND cents>0)
 OR (unit IN ('kg','L','each') AND milli>0 AND (unit<>'each' OR milli%1000=0)
 AND ((kind='purchase' AND cents>0) OR (kind IN ('use','waste') AND cents=0))))
);
CREATE INDEX inventory_period ON inventory_entries(day);
CREATE INDEX inventory_product ON inventory_entries(lower(label),unit,day);
ALTER TABLE inventory_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY inventory_read ON inventory_entries FOR SELECT USING (md_vendor());
CREATE POLICY inventory_write ON inventory_entries FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());

CREATE TABLE inventory_voids (
 entry_id uuid PRIMARY KEY REFERENCES inventory_entries,
 actor uuid NOT NULL REFERENCES users,
 reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 400),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE inventory_voids ENABLE ROW LEVEL SECURITY;
CREATE POLICY void_read ON inventory_voids FOR SELECT USING (md_vendor());
CREATE POLICY void_write ON inventory_voids FOR INSERT WITH CHECK (md_vendor() AND actor=md_actor());
CREATE VIEW inventory_live WITH (security_invoker=true) AS
 SELECT e.*, CASE WHEN kind='purchase' THEN milli ELSE -milli END AS delta
 FROM inventory_entries e WHERE NOT EXISTS (SELECT FROM inventory_voids v WHERE v.entry_id=e.id);

-- Only wake authenticated readers. No customer data travels in a frame.
CREATE FUNCTION operations_refresh() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
DECLARE room text;
BEGIN
 IF TG_TABLE_NAME='order_audit' THEN
  room := 'orders-'||(NEW.document->>'user_id');
  INSERT INTO delivery_outbox(stream,payload) VALUES (room,jsonb_build_object('kind','refresh','room',room));
 END IF;
 INSERT INTO delivery_outbox(stream,payload) VALUES ('kitchen',jsonb_build_object('kind','refresh','room','kitchen'));
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION operations_refresh() FROM PUBLIC;
CREATE TRIGGER refresh_order AFTER INSERT ON order_audit FOR EACH ROW EXECUTE FUNCTION operations_refresh();
CREATE TRIGGER refresh_work AFTER INSERT ON kitchen_events FOR EACH ROW WHEN (NEW.line_id IS NOT NULL) EXECUTE FUNCTION operations_refresh();
CREATE TRIGGER refresh_stock AFTER INSERT ON inventory_entries FOR EACH ROW EXECUTE FUNCTION operations_refresh();
CREATE TRIGGER refresh_void AFTER INSERT ON inventory_voids FOR EACH ROW EXECUTE FUNCTION operations_refresh();
