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
- **Phase 2 — Observe.** SQL views and a Grafana dashboard (sleep score trend, steps vs target, readiness, sleep stages, resting HR).
- **Phase 3 — Later.** Webhooks for near-real-time updates.

## What data

Resources currently supported by the CLI from `/v2/usercollection/`. `--all` selects all of them.

| Endpoint | What it is |
|---|---|
| `workout` | workout type, timing, intensity, source, calories, and distance |
| `daily_sleep` | nightly sleep score + contributors |
| `daily_spo2` | overnight oxygen saturation and breathing disturbance index |
| `daily_activity` | steps, calories, activity times, targets |
| `daily_stress` | Oura's daily stress and recovery summaries |
| `daily_readiness` | readiness score + contributors |
| `heartrate` | timestamped heart-rate samples and their sources |
| `sleep` | per-period detail (stages, HRV, HR, breath) |
| `vO2_max` | VO₂ max readings when available |

## Authentication

Oura now requires **OAuth2** (authorization-code + PKCE) for individual access; the old
Personal Access Tokens are being phased out. Register an application at
<https://cloud.ouraring.com/oauth/applications> and put the credentials in `.env`:

```bash
cp .env.example .env   # then fill in CLIENT_ID, CLIENT_SECRET, and REDIRECT_URI
```

Scopes used by the current CLI: `daily` (plus `personal` to identify the account).

## Setup

```bash
cp .env.example .env        # fill in CLIENT_ID, CLIENT_SECRET, and REDIRECT_URI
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

`fetch` and `backfill` accept one supported resource or `--all`. `sync` accepts
one or more explicit resources or `--all`; unsupported or conflicting
selections are rejected before any Oura request. `--to` is optional and
defaults to today.

For `heartrate`, `--from` starts at midnight UTC and `--to` includes that UTC
day by requesting through midnight of the next day.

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
Postgres. Re-running the same data is safe, but replaying an older run can
replace newer values. The scheduled service pins its resource list explicitly.
See [daily sync setup](docs/daily-sync.md) for OAuth scopes and safe replay.

## Development

The Go and golangci-lint versions match CI. `just check` is the shared local and
CI verification command; it also requires ShellCheck on your `PATH`.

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
just check        # format gate, vet, build, Go lint, ShellCheck, race tests
just fmt          # rewrite formatting
just test -run TestGet -v
```

CI runs `just check`'s checks on every push to `main` and every pull request.
`govulncheck` runs weekly, and Dependabot opens update PRs weekly.

## License

See [LICENSE](LICENSE).
