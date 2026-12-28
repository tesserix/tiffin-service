-- A single owner-executed row for the shared menu. Never expose account
-- identifiers or small order totals. Each checkout counts once across days.
CREATE VIEW public_community WITH (security_barrier=true) AS
SELECT (
  SELECT count(*) FROM users u
  WHERE NOT EXISTS (SELECT FROM admin_emails WHERE email=u.email)
    AND NOT EXISTS (SELECT FROM chef_emails WHERE email=u.email)
    AND NOT EXISTS (SELECT FROM driver_emails WHERE email=u.email)
) AS customers,
CASE WHEN count(*) > 10 THEN count(*) END AS orders
FROM orders;
