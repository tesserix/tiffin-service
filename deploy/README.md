# Mother’s Den production release

These are proposed CloudFormation stacks. No step should change the Fe3dr apex,
existing applications, pool providers, RDS instance or shared routing tables.
Run release operations on GitHub-hosted runners. Keep management operations
separate from the repository’s artifact publisher.

## Preflight

- Confirm the production account 838547582458, Mumbai region, VPC
  vpc-025f1580efc00ec41 and prod-postgres. Verify the two proposed /26 ranges
  are still free, both private route tables retain working shared NAT, and
  the Fe3dr client group still permits only PostgreSQL to prod-postgres.
  Check the existing pool ap-south-1_oPD9yBUzP still maps verified Google
  email and serves login.fe3dr.com. No new Google secret is needed.
- The production database role has eight slots. Reserve seven Lambda executions
  with one connection each. Release idle sessions after requests and enforce a
  five-minute role timeout in mothersden only via deploy/029.sql. Monitor
  DBConnections, FreeableMemory, Lambda Throttles, Errors and Duration. CloudFront shares only the public menu (3s),
  configuration and rewards catalogue (5s) across API requests. Checkout
  still validates availability against PostgreSQL. There is no provisioned concurrency. Existing
  NAT and RDS charges continue. Secrets Manager, logs, API Gateway, Lambda,
  S3, CloudFront and Cognito may incur additional charges.
- Require a green ci run for the approved main revision, named rollout and
  initial migration approval, and a confirmed owner address. Inspect each
  change set. Stop on any shared resource modification or replacement.
  Do not apply the older shared/prod Terraform definition that omits Fe3dr.
- Production stack administration needs an authorized hosted operations
  identity. The publisher can only write the two release destinations.
  It cannot create its own role, grant permissions or read database secrets.

## First release

1. Apply foundation.yml in ap-south-1 with named IAM capability. The management
   principal and GitHub main branch can assume tiffin-service-production-deploy.
   Apply certificate.yml in ap-south-1 with IAM capability. The custom resource requests the certificate through ACM in us-east-1 because regional policy disallows CloudFormation there. Add just the ACM DNS validation CNAMEs
   at the authoritative DNS provider and check issuance.
2. From an approved private hosted maintenance connection to prod-postgres,
   run psql -X on postgres with bootstrap.sql and the approved owner supplied
   as the psql variable owner. Use TLS with hostname verification. This
   script creates a fresh database and a disabled application login. It
   refuses an existing database or role. On partial failure inspect ownership,
   grants and migration state before taking any further action.
3. Run check.sql as a maintenance principal with permission to set the app
   role. Set the initial SCRAM password for mothersden_app using the generated
   mothersden/production/postgres secret through a protected password input,
   then enable LOGIN. Never print credentials or pass them in command arguments.
   Check the app role cannot modify kitchen allowlists or schema. Later
   migrations require a separate reviewed release. Never run local fixtures.
4. Dispatch ci with stage-api on the approved main SHA. Use that exact SHA
   as Release and the issued certificate ARN as Certificate for service.yml
   in ap-south-1 with IAM capability. The regional API uses the AWS Lambda
   Web Adapter extension on port 8080. Check the stack and Lambda readiness.
5. Dispatch ci with publish-site on the same SHA. Verify the revision before
   publication. Create only the mothersden.fe3dr.com and
   admin-mothersden.fe3dr.com CNAMEs to DnsTarget after inspecting existing
   records. Do not touch fe3dr.com or its current customer and vendor portals.

## Acceptance

Verify TLS, direct reloads of /checkout and /admin, Google authorization
and return on both hosts, denial of nonstaff on the kitchen host, logout,
and rejection of development login and direct API access. Confirm secure
host-only cookies and uncached API responses. Verify photo upload and read,
chat expiry on the next request, and order flows using approved test data.
No automatic rollback or cleanup of live resources.

The current address lookup still uses the local Melbourne postcode table.
Confirm the delivery area and charges before accepting real orders. Review
customer-data retention and kitchen settings. Mobile sign-in is separate.

## Stripe vendor verification

Set the repository Actions secret MOTHERSDEN_STRIPE_ACCOUNT to the designated
Stripe account ID. The publish job adds only this identifier to the private
API zip after downloading the hosted artifact. Never store a Stripe API key
in this setting. On the production kitchen host, sign in as an owner and open
Settings. Follow the account-specific dashboard link, then use a restricted
live key with read access to account details. Verification calls GET /v1/account
and requires an exact account match before encrypted storage. Verify charges
and payouts status. This does not activate checkout or create charges.

## Customer isolation (009)

The initial bootstrap creates the first eight migrations. Apply deploy/009.sql
to mothersden as its table owner with psql -X after the identity-aware release.
The script checks ownership, role grants and schema history before applying
the policies in one transaction. Existing installations must never run bootstrap
again. For first installs keep the approved vendor email list out of Git.

The Lambda connects as mothersden_app. Each pool checkout sets the verified
user ID, email and portal scope together. Unauthenticated requests clear all
three. A verified login can upsert only its own email. Customer requests can
read and update only their own records. Vendor access additionally requires
the user ID and email to match an existing admin_emails entry. Table owners
bypass RLS for maintenance and narrowly scoped triggers. Never use a table
owner or BYPASSRLS role for the application. Keep the database network private.
The application is trusted to supply the identity, so SQL must remain
parameterized and callers must never be allowed to run arbitrary SQL.

Test with the hosted ci job, which uses a disposable database and a single
connection shared across multiple customer identities. Never run the fixture
scripts against production. After deployment, run the hosted portal check
and verify that unscoped reads as the application role return zero private rows.

## Google account selection

Cognito Classic omits prompt when forwarding to the built-in Google provider.
The Mother’s Den app client uses MothersDenGoogle, an OIDC provider dedicated
to this client. Its authorization endpoint accepts only the configured client
and the exact Cognito callback. The browser goes to Google with select_account.
Cognito handles the Google code, token exchange, signature and verified email.
The kitchen portal still requires explicit, database-backed owner membership.
The two portals link app records by verified email as before. A new federated
Cognito profile can appear on first sign-in with the dedicated provider.

For the service change set supply GoogleClientId and GoogleClientSecret from
the existing production Google SecureStrings under /fe3dr/production/auth/google/
using a protected in-memory parameter stream. Never pass them on the command
line, print the provider configuration, or store them in GitHub artifacts.
Reuse previous values for unrelated deployments. Run the production portal
workflow after publishing both the Lambda and web release. It requires the
picker on regular sign-in and vendor recovery, and stops before credentials.

## Order records and live chat (010)

Apply deploy/010.sql as the mothersden owner after 009 and before publishing
the checkout API. The checkout request ID is unique per customer. Preserve
it across retries and retire it after a successful response. Changing an
existing request returns 409. An order with at least one delivery and no
outstanding days receives one invoice. Only verified PayID receipts count
as confirmed payment. Cancelled meals are excluded. Carried fees are added
once. These are commercial invoices without a GST claim.

PostgreSQL holds the invoice snapshot and audit queue. Every five minutes
EventBridge invokes the Lambda adapter to copy up to 20 revisions to the
private Archive bucket. A revision is marked archived only after all writes
succeed. Monitor pending rows by age in order_audit. Investigate persistent
backlogs in the Lambda log group. Vendor Finance exports read the database,
including when S3 is temporarily unavailable. Audit CSV contains private
billing information and must be handled as customer data.

The WebSocket relay only carries refresh and typing signals. Tickets come
from authenticated sessions. The customer thread and assigned staff member
share a room. Recheck all data through the scoped API. When socket routes
change, publish a new API Gateway deployment for the live stage.

## Notification delivery (011)

Apply deploy/011.sql as the mothersden owner after 010. No historical
records are enqueued. Stage both Lambda packages from the same main commit.
The service role can publish only to the encrypted delivery queue. Its
database scope can read and acknowledge pending events. Each successful
publish clears the private payload in PostgreSQL. The API tries immediately
after a write. A one-minute EventBridge rule retries stranded events.

Chat signals carry a visit-specific room reference and never message text.
WebSocket typing expires after four seconds and uses HTTP when disconnected.
Delivery and read acknowledgements are monotonic. A read receipt means that
the receiving conversation was visible, not that someone understood the text.

Customer mail comes from orders@fe3dr.com through the verified production
identity in ap-south-1. The account suppression settings and domain defaults
remain in effect. Order received is distinct from kitchen acceptance.
Invoice links go to authenticated order history. Do not put signed download
links or payment credentials into email. The worker stores only an event ID,
state, expiry and SES message ID in its receipt table for 60 days.

Inspect PublishAlarm, DeliveryAgeAlarm and FailedAlarm in CloudWatch.
The alarms have no external subscriptions. Failed events go to the encrypted
dead-letter queue after five receives and expire after 14 days. Inspect only
metadata when troubleshooting. For an uncertain SES response, a sending
receipt blocks blind retries. Reconcile with SES before authorizing remediation.
A sent receipt means SES accepted the email. It does not certify inbox delivery.
Never redrive the entire queue to retry one event.

## Customer and staff isolation (023)

One database serves one kitchen. The customer and admin domains are two
portals for that kitchen. There is no business identifier on orders, staff
memberships, catalogue entries or storage objects. Keep independent businesses
in separate deployments with separate roles, databases, keys and buckets.

Apply deploy/023.sql after 022 with the database owner's connection and
specific migration approval. It changes policies, functions and views in one
transaction without rewriting orders. The runtime role must remain a
non-owner without BYPASSRLS or schema creation privileges. The API is the
trust boundary for the PostgreSQL session settings. Never distribute its
database credentials to clients.

| Tables | Boundary |
| --- | --- |
| users, addresses, orders, order_days, order_lines, order_rewards, invoices | Verified customer identity or owner. Fulfilment access depends on role, date and status. Invoices exclude fulfilment. |
| reviews, review_replies | Private submissions by default. The public view includes opted-in, visible reviews with aliases and kitchen replies. |
| points_ledger, referrals | Customer records, authorized operations and delivery credit. |
| chat_threads, chat_messages, notifications | Own conversations and recipient feeds. The queue view returns only the caller's position and count. |
| admin_emails, chef_emails, driver_emails, team_identities, role_changes | Membership checks and owner-managed roles. |
| kitchen_events, item_recipes, portion_rules, inventory_entries, inventory_voids | Kitchen role policies. Recipe writes and inventory access require the owner. Portion edits also allow chefs. |
| secrets, pii_access, order_exports, order_audit, delivery_outbox | Privileged actions and separate background processing scopes. |
| items, item_components, item_images, item_sizes, menu_days, day_overrides, rewards, settings | Shared service reads and owner writes. Keep the public API projection explicit because raw settings contain private kitchen details. |
| portion_catalogue, schema_migrations, portion_changes | No runtime writes. The first two are readable metadata. The audit table has no runtime grant. |

Run check-isolation.sql and check-boundaries.sql only in disposable hosted CI.
After rollout verify the migration record, runtime grants and RLS metadata.
The expected count is 37 of 40 tables with RLS. All runtime-writable tables
must have RLS. Invoice downloads return the authorized PDF directly. The API
can archive it without read access to the archive bucket.

## Saved delivery routes (024)

Apply deploy/024.sql after 023 before the new API. The two nullable address
columns inherit the existing customer and owner policies. No backfill is
required. A successful route lookup records both endpoints and its timestamp.
Use road distance for fees and the minimum food amount per day. Reprice from
current settings on every checkout. A change to either endpoint invalidates
the route, and after seven days a new route is required. A previously placed
delivery retains its distance when the account address changes.

## Expense submissions (025)

Apply deploy/025.sql after 024 before updating the API and web exports.
Signed-in users can submit their own expenses and see their own review status.
Only owners can post to inventory, choose a different payer or review requests.
Existing entries retain their original recorder and have an unknown payer.

## Shared expenses (026)

Apply deploy/026.sql after 025 before updating the API and web exports.
Owners assign shares and record repayments made outside the service.
Splits are versioned. Voiding a purchase removes its shares while preserving
real repayments. A positive balance means the person should receive money.
Personal accounts can read only their own totals.
