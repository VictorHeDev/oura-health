# Daily Oura sync (Linux)

The optional systemd user timer runs around **14:00 UTC** daily. `sync` uses
today in UTC and the six preceding calendar days, including both endpoints.
The service names all nine resources explicitly so new CLI resources do not
change the job. The same service handles manual starts and timer starts, so
those runs cannot overlap. It has a 30-minute timeout.

## Install

Use one Unix account on one host to run this job against the migrated
PostgreSQL database. From the project checkout:

```bash
state="$HOME/.local/state/oura-health"
units="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
install -d "$HOME/.local/bin" "$units"
install -d -m 700 "$state" "$state/runs"
go build -o "$HOME/.local/bin/oura-health" ./cmd/oura-health
install -m 644 deploy/systemd/oura-health-sync.{service,timer} "$units/"
```

Before enabling the timer, put your OAuth `.env` and current `.oura-tokens.json`
in `$state`, with mode `600` for each. The scheduled resources need the Oura
scopes `daily heartrate workout spo2 heart_health`; `heart_health` covers
`vO2_max`. The timer does not sync personal info. If an existing `.env` defines
`SCOPE`, it overrides the helper's default. Re-authorize with an explicit
scope argument so the scheduled grant is unambiguous:

```bash
./scripts/oauth-login.sh 'daily heartrate workout spo2 heart_health'
```

This uses the same `.env` client configuration and redirects. Set
`DATABASE_URL` in the private `.env` if the CLI's default local database is not
the intended target. An exported `DATABASE_URL` in your user service manager's
environment takes precedence over `.env`.

Copy the token without changing its modification time, which is used to
calculate token expiry:

```bash
install -m 600 .oura-tokens.json "$state/.oura-tokens.json"
touch -r .oura-tokens.json "$state/.oura-tokens.json"
```

Treat the token in `$state` as authoritative once scheduling starts. Refresh
rotates the token, so do not alternate between copies or overwrite it when
updating the binary or unit files. Keep the state directory on private storage
outside your checkout. Files created by the job use an owner-only permission
mask.

Enable the timer as the service account. For an unattended host, enable
lingering for that account so its user manager runs at boot and after logout.

```bash
loginctl enable-linger
systemctl --user daemon-reload
systemctl --user enable --now oura-health-sync.timer
```

## Check status and recover

```bash
systemctl --user list-timers --all oura-health-sync.timer
systemctl --user status oura-health-sync.service
journalctl --user -u oura-health-sync.service --since '2 days ago'
```

Check for `sync succeeded` after the daily schedule. Compare the last and next
timer starts if it is missing. A skipped schedule while the user manager was
down can trigger one catch-up run when the timer resumes; that run still uses
the current seven-day window. There are no automatic failure alerts. If an
outage leaves a gap outside that window, use `backfill` for the missing dates.
The timer does not queue every missed day. A graceful stop cancels active
requests and removes the incomplete staging run. A forced
kill can leave partial run files; only `sync fetched: run=...` marks a complete
fetched run. If that line or run name is lost, inspect private run directories
and prefer a fresh `sync`.

An unsuccessful run exits nonzero. The journal shows the failing stage and, for
HTTP fetch failures, the resource and numeric status. It does not print API
response text, page contents, credentials, or database errors. The Oura client retries fetch responses with HTTP 429 or 5xx only when the
`Retry-After` delay fits its retry budget; otherwise it stops without an early
retry. OAuth refresh is not retried automatically, including on 429, because
the server may have rotated the refresh token. For a refresh failure, check the
private OAuth configuration and token, then repeat OAuth login if required.

Start a run on demand with `systemctl --user start oura-health-sync.service`.
For direct CLI maintenance that shares the token or database, stop the timer,
wait for any running service to finish, do the maintenance, then restart the
timer:

```bash
systemctl --user stop oura-health-sync.timer
systemctl --user stop oura-health-sync.service
# Run maintenance only after the service has stopped.
systemctl --user start oura-health-sync.timer
```

## Replay and retention

`sync fetched: run=...` identifies a complete set of saved pages, even if
PostgreSQL is unavailable or import fails afterward. After fixing the database,
use the saved directory named in the journal. `import` reads local pages and
upserts the same rows without calling Oura. First check whether a newer sync
already succeeded. Prefer a fresh sync if it did, because replaying old data
can overwrite newer rows.

```bash
cd "$HOME/.local/state/oura-health"
umask 077
systemctl --user stop oura-health-sync.timer
systemctl --user stop oura-health-sync.service
run_name='replace-with-the-run-name-from-the-journal'
"$HOME/.local/bin/oura-health" import --run "runs/$run_name"
systemctl --user start oura-health-sync.timer
```

Run manual imports from a private terminal because the interactive CLI can
display detailed errors. As a retention policy, keep successfully imported
runs for at least 30 days for replay. Keep runs with failed imports until
you recover them. Review and remove older runs by hand when you no longer need
them. Keep any backups private as well. The timer never prunes run data or
tokens.

## Uninstall

```bash
systemctl --user disable --now oura-health-sync.timer
systemctl --user stop oura-health-sync.service
systemctl --user clean --what=state oura-health-sync.timer
rm "${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"/oura-health-sync.{service,timer}
systemctl --user daemon-reload
```

This leaves the PostgreSQL data, credentials, and saved runs in place. Remove
the installed binary separately if you no longer use it. Disable lingering
only if the account has no other services that need it.
