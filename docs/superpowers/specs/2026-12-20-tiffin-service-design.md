# Tiffin service: design

Status: draft for approval. Nothing is built until this is approved.

## Intent

A home-based tiffin service sells daily meals. Customers browse a rolling
14-day menu and order single days or in bulk. The owner and cooks publish menus,
run the kitchen queue and see how the business is doing. It is hosted on the
development AWS account first, run locally with Docker Compose before that, and
every AWS resource is tagged so its real cost can be read per product.

## Goals

- Customer site: responsive, clean, mobile-first. Shows today through today+13.
- Order in bulk (several days, one checkout) or a la carte (pick items per day).
- Owner site: menu and thali management with photos and prices, order queue for
  chefs, delivery details, customer audit, analytics, reviews.
- One Go API with small reusable internal packages. No extra services.
- Cost visibility: every resource carries the cost-allocation tags below.

## Non-goals

- Multi-kitchen or multi-tenant marketplace. One kitchen.
- Native mobile apps, driver tracking, loyalty or coupons in v1.
- Production hosting. Development account only until the owner signs off.

## Anti-goals

- A site that looks templated or AI-generated.
- Customers able to see or order beyond the 14-day window, or to order a day
  the owner has not published.
- A cancellation fee computed on the client, or by anything but one server function.

## Rules

**Window.** Owner publishes up to 30 days ahead. Customers see only
`today .. today+13` (kitchen time zone). No job is needed: the window is a query
filter, so the next day appears at midnight.

**Order model.** An order has one or more delivery days. Each delivery day is
its own fulfilment unit with its own status, cutoff, fee and refund, so one day
can be cancelled without touching the rest of a bulk order.

**Modify and cancel**, measured from the day's delivery time:

| Time before delivery | Modify | Cancel | Fee |
|---|---|---|---|
| more than 24h | yes | yes | none |
| 24h to 6h | no | yes | small fee (default 10% of the day's total) |
| 6h to 3h | no | yes | 50% |
| 3h to 15 min | no | yes | 100% |
| under 15 min | no | no | n/a |

Fee percentages and thresholds are owner-configurable settings, defaults above.
The fee is computed in one function, `billing.CancellationFee(now, deliveryAt, total)`,
covered by table tests at every boundary.

**Delivery fee.** Charged per delivery day, in AUD, by distance from the kitchen:

| Distance | Fee |
|---|---|
| up to 7 km | free |
| over 7 km, up to 12 km | AUD 3.50 |
| over 12 km, up to 20 km | AUD 7.00 |
| over 20 km | AUD 12.00 |

Computed in one function, `billing.DeliveryFee(distanceKm)`, with boundary tests
at 7, 12 and 20 km. Bands and amounts are owner-editable settings. The distance
is fixed when the customer saves an address and the fee is shown before checkout.
The delivery fee is part of the day's total, so the cancellation percentages
apply to items plus delivery.

**Payment.** Cash on delivery now; Stripe later. There is no Stripe account yet,
so v1 ships COD only. Stripe sits behind a `payments.Provider` interface and a
feature flag, off until the account exists. Stripe cancellations refund the total
minus the fee. For cash on delivery the fee is recorded as owed on the customer
account and added to their next order.

**Kitchen queue.** Per delivery day: `placed -> accepted -> preparing -> ready ->
out_for_delivery -> delivered`, plus `cancelled`. Chefs accept and advance;
delivery address, phone and notes are on the card.

## Architecture

```
web (Next.js)  ->  api (Go, one service)  ->  Postgres (shared RDS, own database)
                         |-> S3 (photos)   |-> SNS/SQS (events, notifications)
```

Go packages inside the one API: `menu`, `orders`, `billing` (fees, Stripe, COD),
`kitchen` (queue), `customers`, `reviews`, `analytics`, `media`, `notify`.
Each package owns its tables and exposes a small interface; handlers stay thin.

One Next.js app with two route groups: the customer site at `/` and the owner
site at `/admin`, guarded by role. Splitting into two deployables later is
mechanical.

Analytics (owner): orders per day, active customers, new vs returning, most
reordered items, revenue, cancellation rate and fees, review ratings.
Customer audit: order history, cancellations, owed fees, contact details.

## Auth

Amazon Cognito with Google as the identity provider. One user pool for the
product, one app client for the customer site and one for the owner site, both
tagged.

- Customers: sign in with Google, role `customer`.
- Owner site: same pool, same Google sign-in, but access is limited to
  `samyak.rout@gmail.com`. Enforced in two places: a Cognito pre-token trigger
  and the API, which checks the verified email against an `admin_emails`
  allowlist table seeded with that one address. Any other Google account signs
  in as a customer and gets 403 on `/admin`.
- Chefs and cooks cannot sign in to `/admin` until the owner adds them to the
  allowlist. Not needed for v1.
- Locally, `AUTH_MODE=dev` uses a seeded login stub. It is refused at startup
  when the environment is not local.

## Secrets

No AWS Secrets Manager, to avoid per-secret cost. Product secrets (Stripe keys
later, Google client secret, webhook signing keys, geocoding config) live in a
`secrets` table in the product's own database on the shared RDS.

- Values are envelope-encrypted before insert. One KMS key (about USD 1 per
  month, tagged) wraps a data key; the table never holds plaintext.
- Write-only through the owner API: values are never returned, only a
  "set / not set" flag and last-updated time.
- The API role has no access to other products' databases, and no other role
  can read this table.
- Locally the data key comes from an env var, never committed.
- Trade-off accepted: no automatic rotation and no per-secret audit trail from
  AWS. Rotation is a manual owner action that writes a new row version.

## Privacy and sign-in (added after approval)

- Browsing is public. Placing an order needs a signed-in account with a phone
  and delivery address, enforced by the API, not only the UI.
- Owner list views (kitchen queue, customers, reviews) return masked data:
  first name and last initial, masked email and phone, suburb and postcode
  only. Full contact details come from an explicit "show contact" call that
  writes a `pii_access` audit row.
- Logs go through a redacting handler: emails and phone numbers are scrubbed
  from messages, errors and values, and sensitive attribute names are dropped.
  Request paths are logged as route templates, never with ids or bodies.
- Customers see only their own full details.

## Clients

- Web: Next.js, customer site at `/`, owner site at `/admin`.
- Native: Expo app in `mobile/` for customers (menu, cart, checkout, orders,
  account). Owner functions stay on the web for now.
- One visual system across all three: white surfaces, near-black text, a single
  red brand colour, image-first cards, large touch targets.

## Kitchen rules, loyalty and deliveries (added after approval)

- Brand: Mother's Den Tiffin Service.
- **Schedule:** per weekday the owner sets open/closed, delivery window and an order
  cut-off (N days before at HH:MM). `availability.Compute` is the single rule for
  whether a day takes orders: pause > closed day > cut-off > meal cap.
- **Over-commit control:** a default meal cap per day plus per-date overrides
  (close a date, change its cap, add a customer-visible note). Orders for the
  same date serialise on an advisory lock, so concurrent orders cannot exceed
  the cap; modifying a day re-checks it without double-counting its own meals.
- **Loyalty:** append-only `points_ledger`. 5 points per $1 of food (delivery
  excluded), 1 point = 1 cent, tier multipliers 100/125/150% by lifetime points.
  Points are credited once when a day is delivered, spent on rewards attached
  to a delivery day, and refunded in full if that day is cancelled. Redemption
  locks the user row so two orders cannot spend the same points. Every member
  has a unique id (`MD-XXXX-XXXX`, Crockford base32). Owner adjustments need a
  reason, are audited and cannot take a balance below zero.
- **Deliveries:** the delivery page plans the route from the kitchen over
  straight-line distance: exact for up to 9 stops, nearest-neighbour plus 2-opt
  above that. Arrival times assume 30 km/h plus 4 minutes per stop and stops past
  the window are flagged. Delivered stops leave the route; marking an order
  delivered fulfils it and credits points.

## Local development

`docker compose up` runs: Postgres, the API, the web app, MinIO (photos),
LocalStack (SNS/SQS) and Mailpit (email). Seed data gives a 30-day menu, one
owner, one chef and a few customers.

## AWS

Terraform lives in `aws-foundation/products/tiffin-service/development`, like
`co-parenting`. It adds a dedicated subnet pair in the existing development VPC,
a database and role on the shared RDS, the API on Lambda behind a function URL,
SQS/SNS on the shared messaging stack, and an S3 bucket for photos.

Cost tagging, applied through provider `default_tags` (same convention as
`co-parenting`): `product=tiffin-service`, `environment=development`,
`managed-by=terraform`, `cost-center=tiffin-service`, `owner=tesserix`,
`stack=tiffin-service-development`. The tags are activated as cost-allocation
tags and a budget filtered on `product=tiffin-service` alerts on spend.
Shared RDS cost is split by an agreed share, noted in the stack README.

## Approaches considered

1. **Single Go API plus one Next.js app (recommended).** Fewest moving parts,
   matches Tesserix stacks, cheap on Lambda. Chosen.
2. Separate customer and owner apps. Cleaner deploy boundary, doubles build and
   hosting for a one-kitchen service. Later, if needed.
3. Go service per domain (menu, orders, billing). Rejected: far too heavy.

## Calls I made (correct any)

- Go with Gin, Next.js 16, Postgres, matching existing Tesserix stacks.
- Migrations live in this repo for the AWS-hosted app. Confirm against the
  `tesserix-k8s` SQL rule, which was written for GKE.
- Fee gap: the brief leaves 6h to 3h unstated. I treat it as 50%.
- Distance is straight-line (haversine) from the kitchen to the geocoded
  address, not road distance. Cheap and predictable; road distance later if needed.
- Band edges are inclusive at the lower band (exactly 7 km is free).
- Currency is AUD throughout; amounts stored as integer cents.
- Small fee default is 10%; the brief only says "small".
- Auth is Cognito with Google (your call). Local uses a dev-only stub.
- Secrets are KMS-envelope-encrypted in the product database. One KMS key is
  a small fixed cost; the alternative, a key in Lambda environment variables,
  is weaker and I would not choose it.
- Cognito is a new pool for this product rather than a shared one, so its
  cost and users are tagged and separable.

## Open for you

- Should this reuse an existing Cognito pool instead of a new one?
- Geocoding provider for addresses (default: AWS Location Service, tagged like the rest)?
