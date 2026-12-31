# Step-goal reminder

`oura-health step-reminder` is silent by default. To opt in, choose a positive
daily step goal, a time zone, and an allowed local time window. The start is
inclusive and the end is exclusive; all other times are quiet. The window must
start and end on the same local day.

Example with an illustrative goal. Export `DATABASE_URL` for a dedicated
read-only role with `SELECT` only on `v_step_reminder_activity`. After applying
all migrations, create the role as a database administrator. This example uses
interactive password setup so the password is not stored in shell history:

```sql
CREATE ROLE oura_step_reminder LOGIN NOINHERIT;
```

Then run `\password oura_step_reminder` in `psql`, and grant only connection,
schema usage, and projection access:

```sql
GRANT CONNECT ON DATABASE oura_health TO oura_step_reminder;
GRANT USAGE ON SCHEMA public TO oura_step_reminder;
GRANT SELECT ON v_step_reminder_activity TO oura_step_reminder;
```

Set `DATABASE_URL` using the role's credentials, and export
`VERIFIED_ACTIVITY_SHA256` from your trusted verifier:

```sh
oura-health step-reminder --enable --goal 6000 --timezone America/New_York \
  --window-start 18:00 --window-end 21:00 \
  --state-dir "$HOME/.local/state/oura-step-reminder" \
  --activity-verified-at "$VERIFIED_ACTIVITY_OBSERVED_AT"
```

The command reads `DATABASE_URL` from the environment and does not load `.env`.
It emits a generic line to stdout only for a single valid row for the current
local day with steps below the goal. The projection returns only the date,
validated step count, and snapshot fingerprint. It leaves steps null unless the
stored raw step value is a non-negative integer matching the imported summary.
A recorded zero qualifies, but a missing or null measurement does not, even if
it was imported as zero. Missing, duplicate, or
invalid results and days already at goal are skipped. Configure any schedule or
stdout delivery separately; the command does not install a schedule or send
notifications.

## Freshness

The trusted operator or local job supplies two values for the same observation
after confirming it was freshly fetched for the local day and imported into this
database:

- `VERIFIED_ACTIVITY_OBSERVED_AT`: when the observation was fetched, in RFC3339.
- `VERIFIED_ACTIVITY_SHA256`: the lowercase hex SHA-256 of that exact activity
  JSON object in PostgreSQL's UTF-8 JSONB text representation. The verifier can
  pass the independently observed object as a SQL parameter and use
  `encode(sha256(convert_to(($1::jsonb)::text, 'UTF8')), 'hex')`. Keep the object
  and its fingerprint local, and do not log them.

The projection computes the fingerprint from the stored payload, and the
reminder compares it to the supplied value in the same query that checks the
steps. An intervening import of different data cannot inherit a fresh
confirmation. A successful sync exit alone does not establish that it
fetched or imported today's row. Do not fingerprint an arbitrary current row
and attach the current time, or use the time an old snapshot was reimported.
If you cannot verify the observation, omit either value.

Missing, future, prior-local-day, and over-two-hour-old observations are skipped.
`v_activity` has no freshness signal, and `daily_activity.fetched_at` is set on
insert but does not change on import updates. With no independent confirmation,
even an activity row dated today is skipped.

## Local state

Use the same private, persistent local `--state-dir` for manual and scheduled
runs. It must belong to the running user, with no group or other permissions
(for example, `0700`), and be under a path you control. Each emitted reminder
claims an empty file named for its local date, using an exclusive create so
overlapping runs cannot both emit. The files contain no health measurements.
If the window or freshness expires before stdout, the command releases its
claim. Once stdout is attempted, the command skips retries for that day,
including on write failure. Keep today's marker to preserve deduplication;
older markers can be pruned once their dates are no longer needed.
