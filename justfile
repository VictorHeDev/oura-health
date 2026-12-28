# Format Go sources
fmt:
    gofmt -w .

# Verify the same checks locally and in CI.
check:
    @test -z "$(gofmt -l .)" || { gofmt -l .; echo "unformatted files above, run 'just fmt'"; exit 1; }
    go vet ./...
    go build ./...
    golangci-lint run
    shellcheck scripts/oauth-login.sh
    go test -race -count=1 ./...

# Run tests with the race detector, e.g. just test -run TestGet
test *ARGS:
    go test -race -count=1 {{ARGS}} ./...

# One-time OAuth2 login, writes .oura-tokens.json
auth:
    bash scripts/oauth-login.sh

# Start local Postgres
db-up:
    docker compose up -d

# Stop local Postgres (keeps data volume)
db-down:
    docker compose down

# Open a psql shell in the running Postgres container
psql:
    docker compose exec postgres psql -U oura -d oura_health

# Open a pgcli shell for the local Postgres database
pgcli:
    pgcli "postgres://oura:oura@127.0.0.1:5432/oura_health?sslmode=disable"

# Apply database migrations
db-migrate-up:
    go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres "postgres://oura:oura@127.0.0.1:5432/oura_health?sslmode=disable" up

# Roll back one database migration
db-migrate-down:
    go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres "postgres://oura:oura@127.0.0.1:5432/oura_health?sslmode=disable" down

# Show database migration status
db-migrate-status:
    go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres "postgres://oura:oura@127.0.0.1:5432/oura_health?sslmode=disable" status

# List recipes
default:
    @just --list
