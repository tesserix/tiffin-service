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

Seed data loads on first start. Sign in with the quick picks on `/login`; only
`samyak.rout@gmail.com` is an owner (`ADMIN_EMAILS`). Photos live in the S3 mock
and are lost when it restarts.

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
