-- Existing entries identify only the recorder. Leave their payer unknown.
ALTER TABLE inventory_entries ADD COLUMN payer_id uuid REFERENCES users,
 ADD CHECK (payer_id IS NULL OR cents > 0);

CREATE TABLE expense_requests (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 actor uuid NOT NULL REFERENCES users,
 request_id uuid NOT NULL,
 UNIQUE(actor, request_id),
 day date NOT NULL CHECK (day >= DATE '2000-01-01'),
 kind text NOT NULL,
 label text NOT NULL CHECK (length(trim(label)) BETWEEN 1 AND 100),
 unit text NOT NULL,
 milli bigint NOT NULL,
 cents integer NOT NULL CHECK (cents BETWEEN 1 AND 100000000),
 note text NOT NULL CHECK (length(note)<=400),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','declined')),
 reviewer uuid REFERENCES users,
 CHECK ((status='pending') = (reviewer IS NULL)),
 CHECK ((kind='expense' AND unit='' AND milli=0) OR
        (kind='purchase' AND unit IN ('kg','L','each') AND milli BETWEEN 1 AND 1000000000
         AND (unit<>'each' OR milli%1000=0)))
);
CREATE INDEX expense_by_actor ON expense_requests(actor,created_at DESC);
CREATE INDEX expense_pending ON expense_requests(created_at) WHERE status='pending';
ALTER TABLE expense_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY expense_read ON expense_requests FOR SELECT USING (actor=md_actor() OR md_vendor());
CREATE POLICY expense_submit ON expense_requests FOR INSERT WITH CHECK (actor=md_actor() AND status='pending');
CREATE POLICY expense_review ON expense_requests FOR UPDATE USING (md_vendor() AND status='pending')
 WITH CHECK (md_vendor() AND reviewer=md_actor() AND status IN ('approved','declined'));
