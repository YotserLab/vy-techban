#!/usr/bin/env bash
# e2e-smoke.sh — valida o vertical slice da borda de ponta a ponta:
# provisionamento interno -> login no gateway -> JWT -> rotas
# autenticadas -> negativos (401/404).
#
# Requisitos: provider (8110), authz (8102), authn (8101), gateway (8080)
# rodando com banco migrado. Uso:
#   scripts/e2e-smoke.sh [GATEWAY_URL] [AUTHN_URL] [PROVIDER_URL]
set -euo pipefail

GW="${1:-http://localhost:8080}"
AUTHN="${2:-http://localhost:8101}"
PROVIDER="${3:-http://localhost:8110}"

SLUG="smoke-$(date +%s)"
EMAIL="admin@${SLUG}.dev"
PASSWORD="S3cret!pass"

fail() { echo "FAIL: $1" >&2; exit 1; }
ok()   { echo "OK: $1"; }

http() { curl -sS -m 10 "$@"; }
code() { curl -sS -o /dev/null -w '%{http_code}' -m 10 "$@"; }

# 1. Provisiona tenant (rota interna — nunca via gateway).
http -X POST "$PROVIDER/internal/v1/providers" \
  -d "{\"slug\":\"$SLUG\",\"name\":\"Smoke $SLUG\"}" | grep -q '"id"' \
  || fail "create provider"
ok "provider $SLUG criado"

# 2. Bootstrap do usuário admin (rota interna).
http -X POST "$AUTHN/internal/v1/users" \
  -d "{\"provider\":\"$SLUG\",\"email\":\"$EMAIL\",\"name\":\"Admin\",\"password\":\"$PASSWORD\",\"role\":\"provider_admin\"}" \
  | grep -q '"id"' || fail "bootstrap user"
ok "usuario admin criado"

# 3. Login no gateway (rota pública).
LOGIN=$(http -X POST "$GW/api/v1/auth/login" \
  -d "{\"provider\":\"$SLUG\",\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")
TOKEN=$(echo "$LOGIN" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
[ -n "$TOKEN" ] || fail "login não retornou token: $LOGIN"
ok "login -> JWT emitido"

# 4. Rota autenticada via gateway.
http "$GW/api/v1/auth/me" -H "Authorization: Bearer $TOKEN" | grep -q "$EMAIL" \
  || fail "/me não retornou o usuário"
ok "/me autenticado"

# 5. Escopo provider_admin autoriza escrita em partner.
http -X POST "$GW/api/v1/partners" -H "Authorization: Bearer $TOKEN" \
  -d "{\"slug\":\"p1\",\"name\":\"Parceiro Smoke\"}" | grep -q '"id"' \
  || fail "POST /partners"
ok "POST /partners autorizado por escopo"

# 6. Status agregado da plataforma.
http "$GW/api/v1/platform/status" | grep -q '"status":"ok"' \
  || fail "platform status degraded"
ok "platform status ok"

# 7. Negativos.
[ "$(code -X POST "$GW/api/v1/auth/login" -d "{\"provider\":\"$SLUG\",\"email\":\"$EMAIL\",\"password\":\"wrong\"}")" = "401" ] \
  || fail "senha errada deveria dar 401"
[ "$(code "$GW/api/v1/users")" = "401" ] \
  || fail "rota protegida sem token deveria dar 401"
[ "$(code "$GW/internal/v1/users")" = "404" ] \
  || fail "rota interna deveria dar 404 no gateway"
ok "negativos: senha errada=401, sem token=401, /internal=404"

echo "SMOKE PASS"
