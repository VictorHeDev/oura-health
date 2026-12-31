#!/usr/bin/env bash
# One-time OAuth2 login for Oura (authorization-code + PKCE).
# Saves tokens to .oura-tokens.json (gitignored).
set -euo pipefail

cd "$(dirname "$0")/.."

set -a
# shellcheck source=/dev/null
source .env
set +a
: "${CLIENT_ID:?CLIENT_ID not set in .env}"
: "${CLIENT_SECRET:?CLIENT_SECRET not set in .env}"
: "${REDIRECT_URI:?REDIRECT_URI not set in .env}"

SCOPE="${1:-${SCOPE:-daily heartrate workout spo2 heart_health}}"
USER_AGENT="${USER_AGENT:-oura-health/0.1}"

uri() { printf '%s' "$1" | jq -sRr @uri; }

# 1. PKCE
code_verifier="$(openssl rand -base64 48 | tr -d '\n' | tr '/+' '_-' | tr -d '=')"
code_challenge="$(printf '%s' "$code_verifier" | openssl dgst -sha256 -binary | base64 | tr -d '\n' | tr '/+' '_-' | tr -d '=')"
state="$(openssl rand -hex 16)"

# 2. Authorize URL
auth_url="https://cloud.ouraring.com/oauth/authorize?response_type=code&client_id=${CLIENT_ID}&redirect_uri=$(uri "$REDIRECT_URI")&scope=$(uri "$SCOPE")&state=${state}&code_challenge=${code_challenge}&code_challenge_method=S256"

echo "Open this URL in a browser, log in, and approve:"
echo
echo "  $auth_url"
echo
read -r -s -p "Paste the full redirect URL back here: " redirect
printf '\n'

# 3. Validate state before using the authorization code.
callback_state="$(sed -n 's/.*[?&]state=\([^&]*\).*/\1/p' <<< "$redirect")"
if [[ -z "$callback_state" || "$callback_state" != "$state" ]]; then
  echo "OAuth state missing or mismatch; no token exchange was attempted." >&2
  exit 1
fi
code="$(sed -n 's/.*[?&]code=\([^&]*\).*/\1/p' <<< "$redirect")"
: "${code:?No code found in the pasted URL}"

# 4. Exchange code for tokens
token_tmp="$(mktemp .oura-tokens.json.XXXXXX)"
trap 'rm -f "$token_tmp"' EXIT
chmod 600 "$token_tmp"
curl -fsS -X POST https://api.ouraring.com/oauth/token \
  -H "User-Agent: ${USER_AGENT}" \
  -o "$token_tmp" \
  -d "grant_type=authorization_code" \
  -d "code=${code}" \
  -d "redirect_uri=${REDIRECT_URI}" \
  -d "client_id=${CLIENT_ID}" \
  -d "client_secret=${CLIENT_SECRET}" \
  -d "code_verifier=${code_verifier}"

# 5. Validate before replacing the current token file.
jq -e '
  (.access_token | type == "string" and length > 0) and
  (.refresh_token | type == "string" and length > 0) and
  (.expires_in | type == "number" and . > 0)
' "$token_tmp" >/dev/null
mv -f "$token_tmp" .oura-tokens.json
trap - EXIT
echo "Saved tokens to .oura-tokens.json"
