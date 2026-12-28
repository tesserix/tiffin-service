-- One private route per saved address under the existing addresses RLS.
-- Old rows miss the cache until the first successful route lookup.
ALTER TABLE addresses
 ADD COLUMN route_points double precision[],
 ADD COLUMN route_checked_at timestamptz;
