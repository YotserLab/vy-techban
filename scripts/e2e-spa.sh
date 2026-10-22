#!/usr/bin/env bash
# e2e-spa.sh — replays the exact request sequence the SPA makes after
# login, so "the app opens" is verified, not assumed. Fails if any
# session-critical endpoint breaks; warns on channel-endpoint gaps.
#
#   GATEWAY=http://localhost:18087 PROVIDER_URL=http://172.21.0.22:8110 \
#     AUTHN_URL=http://172.21.0.42:8101 bash scripts/e2e-spa.sh
set -u
GW="${GATEWAY:-http://localhost:18087}"
PROVIDER="${PROVIDER_URL:-http://localhost:8110}"
AUTHN="${AUTHN_URL:-http://localhost:8101}"
SLUG="spa-e2e-$(date +%s)"
PW="Secret123!"

say() { printf '%s\n' "$*"; }
fail() { say "FAIL: $*"; exit 1; }

code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }

# provision a fresh tenant + user (internal endpoints)
pid=$(curl -s -X POST "$PROVIDER/internal/v1/providers" -H 'Content-Type: application/json' \
  -d "{\"name\":\"SPA E2E\",\"slug\":\"$SLUG\"}" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
[ -n "$pid" ] || fail "provider create"
curl -s -X POST "$AUTHN/internal/v1/users" -H 'Content-Type: application/json' \
  -d "{\"provider\":\"$SLUG\",\"email\":\"admin@$SLUG.test\",\"password\":\"$PW\",\"name\":\"Admin\",\"role\":\"provider_admin\"}" >/dev/null

tok=$(curl -s -X POST "$GW/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"provider\":\"$SLUG\",\"email\":\"admin@$SLUG.test\",\"password\":\"$PW\"}" \
  | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
[ -n "$tok" ] || fail "login"
H="Authorization: Bearer $tok"

say "== session-critical sequence =="
for p in /api/v1/auth/me /api/v1/platform/modules; do
  c=$(code "$GW$p" -H "$H")
  say "  $p -> $c"
  [ "$c" = 200 ] || fail "$p returned $c"
done

say "== tolerated gaps (warn only) =="
for p in "/api/v1/backoffice/metrics" "/api/v1/refs" "/api/v1/campaigns" \
         "/api/v1/catalog" "/api/v1/links" "/api/v1/portal/portfolio" \
         "/api/v1/crm/regional" "/api/v1/support/tickets" "/api/v1/marketplace/consents"; do
  c=$(code "$GW$p" -H "$H")
  [ "$c" = 200 ] || say "  WARN $p -> $c"
done

say "SPA-E2E PASS"
