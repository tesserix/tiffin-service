# Mother's Den Tiffin Service

Home-based tiffin service: customers order up to 14 days ahead, the owner and
kitchen run the queue, one Go API behind both. Design: `docs/superpowers/specs/`.

| Path | What |
|---|---|
| `api/` | Go API (Gin, pgx). Domain packages under `internal/`, migrations in `api/migrations` |
| `web/` | Next.js customer site (`/`) and owner site (`/admin`) |
| `mobile/` | Expo customer app |
| `docker-compose.yml` | Postgres, S3-compatible store, API, web |

## Run locally

```sh
docker compose up -d --build     # web on :3000, API on :8080
```

The menu seeds on first start. Owners are configured with `ADMIN_EMAILS`.
Photos live in the S3 mock and are lost when it restarts.

### Local web chat and order walkthrough

Run the following on localhost after the API starts. The optional browser test
uses Python Playwright and installed Chrome. It requires an idle queue, a day
past cut-off or sold out, and an open menu day. It leaves test orders and
transcripts in local Postgres.

```sh
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U tiffin < scripts/localhost.sql
python3 scripts/localhost_e2e.py
```

Use separate browser profiles for each local login at `/login`. The seed adds
customers `mia@example.test`, `ben@example.test`, `zoe@example.test`, owners
`admin1@example.test`, `admin2@example.test` and chat-only `chef@example.test`.
Never load these allowlists or enable mock login outside local development.

On closed dates, **Ask the kitchen** opens an editable dated chat request.
Only a confirmed cash order entered via **Add order manually** bypasses
cut-offs and meal caps. Pauses, explicit closures and menu checks still apply.
Dietary notes apply to all days in one order. Review them before cooking.

Each customer has one persistent PostgreSQL thread. A first message or a
message after closure joins the back of the queue. Each staff account can
accept one chat at a time in arrival order. End a chat to free that account.
The inbox and messages use long polling with a single-process wakeup hub.
The bell shows the last 50 events and refreshes with queue status every 1.5 s.
Transcripts, notes and notifications have no automatic expiry. Set retention,
backup and access policies before using real customer data.

## Test

```sh
docker compose up -d postgres
cd api && go vet ./... && go test -race ./...     # needs Postgres on :55440
cd web && pnpm lint && pnpm exec tsc --noEmit && pnpm build
cd mobile && npx tsc --noEmit && npx expo-doctor
```

Mobile: `EXPO_PUBLIC_API_URL=http://<your-lan-ip>:8080 npx expo start`.

## Not built yet

Cognito + Google sign-in (local mock login only), Stripe (cash on delivery
only), AWS Location geocoding (dev postcode table), KMS-wrapped secrets key
(env key locally), Terraform in `aws-foundation/products/tiffin-service`.
