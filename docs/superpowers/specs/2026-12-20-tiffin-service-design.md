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

**Payment.** Cash on delivery or Stripe. Stripe cancellations refund the total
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
- Local auth is email and password with seeded roles. AWS identity provider is
  open; see below.

## Open for you

- Which identity provider do AWS products use for customer login?
- Geocoding provider for addresses (default: AWS Location Service, tagged like the rest)?
- Is a Stripe test account available for development?
