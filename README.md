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
Only a confirmed manual order entered via **Add order manually** bypasses
cut-offs and meal caps. Pauses, explicit closures and menu checks still apply.
Dietary notes apply to all days in one order. Review them before cooking.

In **Settings → PayID on delivery**, enter the registered recipient and bank
display name. Cash remains available. Clearing both fields disables PayID for
new orders. The local SQL seed supplies a reserved test address when no
configuration exists. Never transfer money to a test recipient.

PayID is a manual transfer at delivery. Each day has its own amount and
reference under **My orders**. The bank does not report payment status to the
app. Check the bank account before confirming receipt in Kitchen or Deliveries.
The API records the verifying owner and timestamp. With the local seed and
Ben's chat from the walkthrough, run `python3 -B scripts/payid_e2e.py` to
simulate a receipt on a new test order.

The selected owner chat displays the saved profile name and customer ID prefix.
The API logs owner name access. Inbox previews and chef views use shortened names.
Each customer has one persistent PostgreSQL thread. A first message or a
message after closure joins the back of the queue. Each staff account can
accept one chat at a time in arrival order. End a chat to free that account.
An active chat ends after 30 minutes without a customer response to the
first unanswered staff message. The API checks deadlines every five seconds.
A customer reply clears the deadline. Staff follow-ups and typing do not reset
it. Waiting for staff never times out. Customers can send another message to
rejoin with the same history.

Only the assigned staff member and customer see each other's typing status.
The browser sends a boolean and the status expires after four seconds without
another update. The top-right bell has a per-browser sound toggle. Browsers
may require a click or keypress before they allow audio.

With the seeded Zoe and admin2 accounts idle and no waiting chats, run
`python3 -B scripts/chat_activity_e2e.py` from the repository root to check
typing, sound, mute, timeout and resumption. It advances only the deadline
for the seeded conversation matching the test reply.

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

## AWS release

See [the production release guide](deploy/README.md) for the proposed CloudFormation
stacks, Google sign-in through Cognito, hosted checks and rollout prerequisites.
Docker keeps its local test login. The production web build uses a static export
and the Go API runs on Lambda. Production chat checks for expiry on requests.

Vendor Settings verifies the designated Stripe account using a restricted
read-only key. Customer card payments, AWS Location geocoding and mobile
Cognito sign-in are still pending.
