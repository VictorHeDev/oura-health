# Oura Health

Track my personal Oura Ring health data: pull it from the [Oura API v2](https://cloud.ouraring.com/v2/docs) into a local PostgreSQL database, then chart it in Grafana.

## Goals

1. **Keep the API key out of this public repo** — credentials live only in `.env` on the server.
2. **Ingest Oura history once**, then keep it fresh with a scheduled sync that never inserts duplicates.
3. **Query and visualize** the data (SQL views + Grafana panels).
4. Answer three questions:
   - Is my sleep score improving over time?
   - Am I exercising enough / hitting my step and activity goals?
   - Do I see maintenance or upward trends (readiness, resting heart rate, activity)?

## Plan / Roadmap

- **Phase 1 — Ingest.** Oura client (pagination, retries), Postgres schema, `backfill` (historical) and `sync` (incremental) commands with id-based upsert.
- **Phase 2 — Observe.** SQL views and a Grafana dashboard (sleep score trend, steps vs target, readiness, sleep stages, resting HR, workouts).
- **Phase 3 — Later.** Webhooks for near-real-time updates; remaining endpoints (SpO2, stress, resilience, VO2 max, cardiovascular age, tags, sessions, rest mode).

## What data

Core resources from `/v2/usercollection/`. The CLI currently supports the first four; `--all` selects those four and does not request `workout` or `heartrate` yet.

| Endpoint | Supported by CLI | What it is |
|---|---|---|
| `daily_sleep` | yes | nightly sleep score + contributors |
| `daily_activity` | yes | steps, calories, activity times, targets |
| `daily_readiness` | yes | readiness score + contributors |
| `sleep` | yes | per-period detail (stages, HRV, HR, breath) |
| `workout` | no | exercise sessions |
| `heartrate` | no | continuous heart-rate samples |

## Authentication

Oura now requires **OAuth2** (authorization-code + PKCE) for individual access; the old
Personal Access Tokens are being phased out. Register an application at
<https://cloud.ouraring.com/oauth/applications> and put the credentials in `.env`:

```bash
cp .env.example .env   # then fill in CLIENT_ID and CLIENT_SECRET
```

Scopes used: `daily`, `heartrate`, `workout` (plus `personal` to identify the account).

## Setup

```bash
cp .env.example .env        # fill in CLIENT_ID and CLIENT_SECRET
./scripts/oauth-login.sh    # one-time OAuth2 login, writes .oura-tokens.json
go run ./cmd/oura-health    # print the last 7 days
```

## Local database

Start Postgres and apply migrations:

```bash
just db-up
just db-migrate-up
```

Open a SQL shell:

```bash
just psql    # psql inside the Postgres container
just pgcli   # optional host pgcli
```

## Fetch, import, and sync

`fetch`, `backfill`, and `sync` require either one supported resource as a
positional argument or `--all` for all supported resources. Unsupported or
conflicting selections are rejected before any Oura request. `--to` is
optional and defaults to today.

Fetch a date range as raw JSON pages (no database writes):

```bash
go run ./cmd/oura-health fetch sleep --from 2026-12-01 --out ./data --token-file ./.oura-tokens.json
```

This writes a timestamped run directory under `./data/` with one file per page
per resource.

Import a saved run directory into Postgres:

```bash
go run ./cmd/oura-health import --run ./data/<run-dir>
```

Fetch and import in one step:

```bash
go run ./cmd/oura-health sync sleep --lookback-days 14 --out ./data --token-file ./.oura-tokens.json
go run ./cmd/oura-health backfill --all --from 2024-01-01 --out ./data --token-file ./.oura-tokens.json
```

`sync` and `backfill` write a local run directory, then upsert the data into
Postgres. Re-running the same data is safe. For scheduled sync, prefer an
explicit resource: `--all` will automatically include new resources as support
is added.

## Development

Tool versions match CI. Installing them the same way on every machine keeps the
local run and the CI run identical:

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
go install golang.org/x/vuln/cmd/govulncheck@latest
```

Optional local DB shell:

```bash
uv tool install pgcli --with psycopg-binary
```

`just psql` uses `psql` inside the Postgres container (no host install).
`just pgcli` uses the host `pgcli` install and connects to the local Postgres port.

Recipes:

```bash
just              # list recipes
just check        # format gate, vet, lint, race-enabled tests
just fmt          # rewrite formatting
just test -run TestGet -v
```

CI runs `just check`'s checks on every push to `main` and every pull request.
`govulncheck` runs weekly, and Dependabot opens update PRs weekly.

## License

See [LICENSE](LICENSE).
