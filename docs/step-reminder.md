# Step-goal reminder

`oura-health step-reminder` is silent by default. To opt in, choose a positive
daily step goal, a time zone, and an allowed local time window. The start is
inclusive and the end is exclusive; all other times are quiet. The window must
start and end on the same local day.

Example with an illustrative goal, using an exported `DATABASE_URL` with read
access to `v_activity` (prefer a database role with only that access):

```sh
oura-health step-reminder --enable --goal 6000 --timezone America/New_York \
  --window-start 18:00 --window-end 21:00 \
  --state-dir "$HOME/.local/state/oura-step-reminder" \
  --activity-verified-at "$VERIFIED_ACTIVITY_OBSERVED_AT"
```

The command reads `DATABASE_URL` from the environment and does not load `.env`.
It emits a generic line to stdout only for a single valid row for the current
local day with steps below the goal. Missing, duplicate, or invalid results and
days already at goal are skipped. Configure any schedule or stdout delivery
separately; the command does not install a schedule or send notifications.

## Freshness

`VERIFIED_ACTIVITY_OBSERVED_AT` is the RFC3339 time when today's activity was
observed by a trusted operator or local job that also confirmed that observation
is now in this database. Supply it only after confirming a fresh observation for
the same local day and database. A successful sync exit alone does not establish
that it fetched or imported today's row. Do not use the current time just to run
the reminder, or use the time an old snapshot was reimported. If you cannot
verify the observation, omit the flag.

Missing, future, prior-local-day, and over-two-hour-old observations are skipped.
`v_activity` has no freshness signal, and `daily_activity.fetched_at` is set on
insert but does not change on import updates. With no independent confirmation,
even an activity row dated today is skipped.

## Local state

Use the same private, persistent local `--state-dir` for manual and scheduled
runs. Each emitted reminder claims an empty file named for its local date,
using an exclusive create so overlapping runs cannot both emit. The files
contain no health measurements. If stdout fails after the claim, the command
still skips retries for that day. Keep today's marker to preserve deduplication;
older markers can be pruned once their dates are no longer needed.
