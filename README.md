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

Core resources from `/v2/usercollection/`:

| Endpoint | What it is |
|---|---|
| `daily_sleep` | nightly sleep score + contributors |
| `daily_activity` | steps, calories, activity times, targets |
| `daily_readiness` | readiness score + contributors |
| `sleep` | per-period detail (stages, HRV, HR, breath) |
| `workout` | exercise sessions |
| `heartrate` | continuous heart-rate samples |

See [`docs/design.md`](docs/design.md) for the full schema, dedup strategy, scheduler, and Grafana views.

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
go run ./cmd/oura-health --help
```

## License

See [LICENSE](LICENSE).
