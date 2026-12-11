# Format Go sources
fmt:
    gofmt -w .

# Verify: format, vet, lint, tests. The pre-push command.
check:
    @test -z "$(gofmt -l .)" || { gofmt -l .; echo "unformatted files above, run 'just fmt'"; exit 1; }
    go vet ./...
    golangci-lint run
    go test -race -count=1 ./...

# Run tests with the race detector, e.g. just test -run TestGet
test *ARGS:
    go test -race -count=1 {{ARGS}} ./...

# One-time OAuth2 login, writes .oura-tokens.json
auth:
    bash scripts/oauth-login.sh

# List recipes
default:
    @just --list
