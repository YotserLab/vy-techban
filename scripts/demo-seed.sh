#!/usr/bin/env bash
# demo-seed.sh — provisions the demo tenant (Aurora Pay, slug "demo")
# and seeds a realistic dataset through the gateway. Light idempotency:
# an existing provider skips provisioning and every POST tolerates
# 409/already-exists, so a re-run is safe (entities without uniqueness
# constraints — proposals, payments, links — are re-created per run).
#
#   bash scripts/demo-seed.sh [--tenant SLUG]
#   GATEWAY=http://localhost:8080 PROVIDER_URL=http://localhost:8110 \
#     AUTHN_URL=http://localhost:8101 bash scripts/demo-seed.sh
set -uo pipefail

GW="${GATEWAY:-http://localhost:8080}"
PROVIDER="${PROVIDER_URL:-http://localhost:8110}"
AUTHN="${AUTHN_URL:-http://localhost:8101}"
SLUG="demo"
while [ $# -gt 0 ]; do
  case "$1" in
    --tenant) SLUG="${2:?--tenant precisa de um valor}"; shift 2 ;;
    --tenant=*) SLUG="${1#*=}"; shift ;;
    *) echo "uso: $0 [--tenant SLUG]" >&2; exit 2 ;;
  esac
done
EMAIL="admin@$SLUG.local"
PW="Demo1234!"
# RUN diferencia as idempotency keys entre execuções: o charge-service
# responde 500 (e não replay) para chave já vista — bug conhecido do
# FindByIdempotencyKey (scan de NULL do LEFT JOIN captures).
RUN="${RUN_ID:-$(date +%s)}"

if [ -t 1 ]; then
  C_G=$'\033[32m'; C_Y=$'\033[33m'; C_R=$'\033[31m'; C_B=$'\033[36m'; C_0=$'\033[0m'
else
  C_G=""; C_Y=""; C_R=""; C_B=""; C_0=""
fi

say()  { printf '%s\n' "$*"; }
hdr()  { printf '\n%s== %s ==%s\n' "$C_B" "$*" "$C_0"; }
fail() { printf '%sFAIL:%s %s\n' "$C_R" "$C_0" "$*"; exit 1; }

CREATED=0; SKIPPED=0; FAILED=0; FAILURES=""
CODE=""; RESP=""; TOK=""

# req METHOD URL [BODY] [AUTH=1] — performs the call, sets RESP + CODE.
req() {
  local m="$1" url="$2" body="${3:-}" auth="${4:-1}"
  local args=(-s -X "$m" -H 'Content-Type: application/json')
  [ "$auth" = 1 ] && [ -n "$TOK" ] && args+=(-H "Authorization: Bearer $TOK")
  [ -n "$body" ] && args+=(-d "$body")
  RESP=$(curl -m 15 "${args[@]}" -w $'\n%{http_code}' "$url")
  CODE=${RESP##*$'\n'}
  RESP=${RESP%$'\n'*}
}

# jget FIELD — extracts .FIELD (string) from the last RESP.
jget() { printf '%s' "$RESP" | sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" | head -1; }

# mk LABEL PATH BODY — counted POST through the gateway (JWT). Prints
# one line per item; keep RESP afterwards to read the created entity.
mk() {
  local label="$1" path="$2" body="$3"
  req POST "$GW$path" "$body"
  if printf '%s' "$RESP" | grep -q '"replayed":true'; then
    SKIPPED=$((SKIPPED+1)); printf '  %s~%s %s (idempotente)\n' "$C_Y" "$C_0" "$label"; return
  fi
  case "$CODE" in
    2*)  CREATED=$((CREATED+1)); printf '  %s+%s %s\n' "$C_G" "$C_0" "$label" ;;
    409) SKIPPED=$((SKIPPED+1)); printf '  %s~%s %s (já existe)\n' "$C_Y" "$C_0" "$label" ;;
    *)   FAILED=$((FAILED+1)); FAILURES="$FAILURES  $path -> HTTP $CODE\n"
         printf '  %s!%s %s -> HTTP %s\n' "$C_R" "$C_0" "$label" "$CODE" ;;
  esac
}

# dts OFFSET — RFC3339 UTC timestamp offset like "-10 days" / "+3 days".
dts() { date -u -d "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u +%Y-%m-%dT%H:%M:%SZ; }

# --------------------------------------------------------------------
hdr "Provisionamento do tenant"
resp=$(curl -s -m 10 "$PROVIDER/internal/v1/providers/by-slug/$SLUG")
if printf '%s' "$resp" | grep -q '"id"'; then
  SKIPPED=$((SKIPPED+1))
  say "  ${C_Y}~${C_0} provider '$SLUG' já existe — indo direto ao login"
else
  req POST "$PROVIDER/internal/v1/providers" \
    "{\"name\":\"Aurora Pay\",\"slug\":\"$SLUG\"}" 0
  case "$CODE" in
    2*)  CREATED=$((CREATED+1)); say "  ${C_G}+${C_0} provider Aurora Pay ($SLUG)" ;;
    409) SKIPPED=$((SKIPPED+1)); say "  ${C_Y}~${C_0} provider já existe" ;;
    *)   fail "provider create -> HTTP $CODE" ;;
  esac
fi

req POST "$AUTHN/internal/v1/users" \
  "{\"provider\":\"$SLUG\",\"email\":\"$EMAIL\",\"password\":\"$PW\",\"name\":\"Admin Demo\",\"role\":\"provider_admin\"}" 0
case "$CODE" in
  2*) CREATED=$((CREATED+1)); say "  ${C_G}+${C_0} admin $EMAIL" ;;
  *)  say "  ${C_Y}~${C_0} admin $EMAIL não criado (HTTP $CODE — provavelmente já existe)" ;;
esac

req POST "$GW/api/v1/auth/login" \
  "{\"provider\":\"$SLUG\",\"email\":\"$EMAIL\",\"password\":\"$PW\"}" 0
TOK=$(jget token)
[ -n "$TOK" ] || fail "login ($CODE): $RESP"
say "  ${C_G}+${C_0} login ok"

# --------------------------------------------------------------------
hdr "Marca e locale (settings)"
set_kv() { mk "setting $1" /api/v1/settings "{\"key\":\"$1\",\"value\":\"$2\"}"; }
set_kv brand.name              "Aurora Pay"
set_kv brand.primary_color     "#7c5cff"
set_kv brand.secondary_color   "#3dd68c"
set_kv whitelabel.tagline      "Pagamentos sem fricção"
set_kv whitelabel.footer       "Aurora Pay — ambiente demo VY TechBan"
set_kv whitelabel.theme        "dark"
set_kv locale.language         "pt-BR"
set_kv locale.currency         "BRL"
set_kv locale.timezone         "America/Sao_Paulo"
set_kv locale.date_format      "dd/MM/yyyy"
set_kv locale.country          "BR"
set_kv config.support_email    "suporte@aurorapay.demo"
set_kv config.support_phone    "+55 11 4002-8922"
set_kv config.default_tariff_level "2"

hdr "Catálogos de referência"
mk "ref brand visa"       /api/v1/refs/brand '{"code":"visa","name":"Visa","meta":"{\"debit\":true,\"credit\":true}"}'
mk "ref brand mastercard" /api/v1/refs/brand '{"code":"mastercard","name":"Mastercard","meta":"{\"debit\":true,\"credit\":true}"}'
mk "ref brand elo"        /api/v1/refs/brand '{"code":"elo","name":"Elo","meta":"{\"debit\":true,\"credit\":true,\"prepaid\":true}"}'
mk "ref bank 001" /api/v1/refs/bank '{"code":"001","name":"Banco do Brasil","meta":"{\"ispb\":\"00000000\"}"}'
mk "ref bank 237" /api/v1/refs/bank '{"code":"237","name":"Bradesco","meta":"{\"ispb\":\"60746948\"}"}'
mk "ref bank 341" /api/v1/refs/bank '{"code":"341","name":"Itaú Unibanco","meta":"{\"ispb\":\"60701190\"}"}'
mk "ref bank 260" /api/v1/refs/bank '{"code":"260","name":"Nubank","meta":"{\"ispb\":\"18236120\"}"}'
mk "ref bank 104" /api/v1/refs/bank '{"code":"104","name":"Caixa Econômica Federal","meta":"{\"ispb\":\"00360305\"}"}'
mk "ref mcc 5411" /api/v1/refs/mcc '{"code":"5411","name":"Supermercados e mercearias","meta":"{}"}'
mk "ref mcc 5812" /api/v1/refs/mcc '{"code":"5812","name":"Restaurantes e bares","meta":"{}"}'
mk "ref mcc 5734" /api/v1/refs/mcc '{"code":"5734","name":"Lojas de software","meta":"{}"}'
mk "ref mcc 4121" /api/v1/refs/mcc '{"code":"4121","name":"Táxis e transporte","meta":"{}"}'
mk "ref mcc 5999" /api/v1/refs/mcc '{"code":"5999","name":"Varejo diversos","meta":"{}"}'
mk "ref acquirer aurora"  /api/v1/refs/acquirer '{"code":"aurora","name":"Aurora Adquirência","meta":"{\"sandbox\":true}"}'
mk "ref acquirer cielo"   /api/v1/refs/acquirer '{"code":"cielo-sim","name":"Cielo (simulada)","meta":"{\"sandbox\":true}"}'
mk "ref arrangement débito"  /api/v1/refs/arrangement '{"code":"arr-debit","name":"Débito à vista","meta":"{\"installments\":1}"}'
mk "ref arrangement crédito" /api/v1/refs/arrangement '{"code":"arr-credit-12x","name":"Crédito até 12x","meta":"{\"installments\":12}"}'

hdr "Pessoas"
PERS=()
person() { # kind name doc email
  mk "person $2" /api/v1/persons \
    "{\"kind\":\"$1\",\"name\":\"$2\",\"document\":\"$3\",\"email\":\"$4\"}"
  id=$(jget id); [ -n "$id" ] && PERS+=("$id")
}
person pj "Padaria Estrela do Sul LTDA"   "11222333000181" "contato@estreladosul.com.br"
person pj "Mercadinho Bom Preço"          "22333444000155" "financeiro@bompreco.com.br"
person pj "Farmácia Vida Saudável"        "33444555000166" "adm@vidasaudavel.com.br"
person pj "Tech Solutions Consultoria"    "44555666000177" "hello@techsolutions.dev"
person pf "Maria Silva"                   "52998224725"    "maria.silva@mail.com"
person pf "João Pereira"                  "11144477735"    "joao.pereira@mail.com"
person pf "Ana Costa"                     "98765432100"    "ana.costa@mail.com"
person pj "Restaurante Sabor e Arte"      "55666777000188" "reservas@saborearte.com.br"
# Re-run: documents dão 409 e PERS fica vazio — refaz a lista via GET.
if [ "${#PERS[@]}" -eq 0 ]; then
  req GET "$GW/api/v1/persons"
  while IFS= read -r id; do PERS+=("$id"); done \
    < <(printf '%s' "$RESP" | grep -o '"id":"[^"]*"' | sed 's/"id":"//;s/"$//')
fi

hdr "Parceiros"
PART=()
partner() { # slug name
  mk "partner $2" /api/v1/partners "{\"slug\":\"$1\",\"name\":\"$2\"}"
  id=$(jget id); [ -n "$id" ] && PART+=("$id")
}
partner "vialink"    "ViaLink Parcerias"
partner "varejoplus" "Rede Varejo+"
partner "payconnect" "PayConnect Serviços"
if [ "${#PART[@]}" -eq 0 ]; then
  req GET "$GW/api/v1/partners"
  while IFS= read -r id; do PART+=("$id"); done \
    < <(printf '%s' "$RESP" | grep -o '"id":"[^"]*"' | sed 's/"id":"//;s/"$//')
fi

hdr "Usuários adicionais"
req POST "$AUTHN/internal/v1/users" \
  "{\"provider\":\"$SLUG\",\"email\":\"ops@$SLUG.local\",\"password\":\"$PW\",\"name\":\"Operador Demo\",\"role\":\"operator\"}" 0
case "$CODE" in 2*) CREATED=$((CREATED+1)); say "  ${C_G}+${C_0} user ops@$SLUG.local (operator)" ;;
  *) SKIPPED=$((SKIPPED+1)); say "  ${C_Y}~${C_0} ops@$SLUG.local (HTTP $CODE)";; esac
req POST "$AUTHN/internal/v1/users" \
  "{\"provider\":\"$SLUG\",\"email\":\"fin@$SLUG.local\",\"password\":\"$PW\",\"name\":\"Financeiro Demo\",\"role\":\"viewer\"}" 0
case "$CODE" in 2*) CREATED=$((CREATED+1)); say "  ${C_G}+${C_0} user fin@$SLUG.local (viewer)" ;;
  *) SKIPPED=$((SKIPPED+1)); say "  ${C_Y}~${C_0} fin@$SLUG.local (HTTP $CODE)";; esac

hdr "Representantes"
mk "rep Carlos Nunes"  /api/v1/representatives "{\"name\":\"Carlos Nunes\",\"code\":\"REP-001\",\"partnerId\":\"${PART[0]:-}\"}"
mk "rep Paula Ramos"   /api/v1/representatives "{\"name\":\"Paula Ramos\",\"code\":\"REP-002\",\"partnerId\":\"${PART[1]:-}\"}"
mk "rep Diego Martins" /api/v1/representatives "{\"name\":\"Diego Martins\",\"code\":\"REP-003\",\"partnerId\":\"${PART[2]:-}\"}"

hdr "Propostas comerciais"
PROPS=()
TITLES=("Terminal POS — Padaria Estrela" "Conta PJ + maquininha — Bom Preço"
        "Link de pagamento recorrente — Farmácia" "Gateway e-commerce — Tech Solutions"
        "Conta PF digital — Maria" "Crédito pessoal — João"
        "Conta PF + pontos — Ana" "Tap-on-phone — Sabor e Arte"
        "Máquina POS extra — Bom Preço" "Antecipação de recebíveis — Tech Solutions")
AMTS=(85000 42000 15990 210000 0 75000 0 60000 48000 300000)
NPART=${#PART[@]}; [ "$NPART" -eq 0 ] && NPART=1
NPERS=${#PERS[@]}; [ "$NPERS" -eq 0 ] && NPERS=1
for i in "${!TITLES[@]}"; do
  amt=${AMTS[$i]}
  amtfield=""; [ "$amt" -gt 0 ] && amtfield="\"amountCents\":$amt,"
  mk "proposal: ${TITLES[$i]}" /api/v1/proposals \
    "{\"title\":\"${TITLES[$i]}\",$amtfield\"partnerId\":\"${PART[$((i % NPART))]:-}\",\"personId\":\"${PERS[$((i % NPERS))]:-}\"}"
  id=$(jget id); [ -n "$id" ] && PROPS+=("$id")
done
DECS=(approved approved approved approved rejected rejected cancelled)
RSNS=("" "" "" "" "score insuficiente" "documentação pendente" "desistência do cliente")
for i in "${!DECS[@]}"; do
  [ "$i" -lt "${#PROPS[@]}" ] || continue
  mk "decision ${DECS[$i]} #$((i+1))" "/api/v1/proposals/${PROPS[$i]}/decision" \
    "{\"status\":\"${DECS[$i]}\",\"reason\":\"${RSNS[$i]}\"}"
done

hdr "Tarifas"
mk "tariff MDR Débito"    /api/v1/tariffs '{"name":"MDR Débito","level":1,"percentBps":99,"fixedCents":0,"version":1}'
mk "tariff MDR Crédito"   /api/v1/tariffs '{"name":"MDR Crédito à vista","level":2,"percentBps":249,"fixedCents":0,"version":1}'
mk "tariff Antecipação"   /api/v1/tariffs '{"name":"Antecipação de recebíveis","level":3,"percentBps":350,"fixedCents":39,"version":1}'

hdr "CRM — leads"
mk "lead Posto Ipiranga"      /api/v1/crm/leads '{"name":"Posto Ipiranga Centro","region":"sudeste","notes":"pediu maquininha"}'
mk "lead Loja de Bike"        /api/v1/crm/leads '{"name":"Bike Shop Montanha","region":"sul","notes":"indicação"}'
mk "lead Rede de Academias"   /api/v1/crm/leads '{"name":"Academia Corpo Livre","region":"sudeste","notes":"quer débito recorrente"}'

hdr "Wallet — contas e créditos"
ACCS=()
account() { # label kind personId
  mk "account $1" /api/v1/wallet/accounts \
    "{\"kind\":\"$2\",\"currency\":\"BRL\",\"personId\":\"${3:-}\"}"
  id=$(jget id)
  if [ -z "$id" ]; then
    # re-run path: creation conflicts (409) carry no id — recover it from the list
    req GET "$GW/api/v1/wallet/accounts" ""
    id=$(printf '%s' "$RESP" | python3 -c "import sys,json;\
items=json.load(sys.stdin).get('accounts') or [];\
print(next((a.get('id','') for a in items if a.get('kind')=='$2'), ''))" 2>/dev/null)
  fi
  [ -n "$id" ] && ACCS+=("$id")
}
account "settlement" "settlement" ""
account "checking PF" "checking" "${PERS[4]:-}"
account "savings PJ"  "savings"  "${PERS[0]:-}"
entry() { # label account amount ref
  mk "entry $1" /api/v1/wallet/entries \
    "{\"accountId\":\"$2\",\"direction\":\"credit\",\"amountCents\":$3,\"reference\":\"$4\"}"
}
entry "aporte inicial"        "${ACCS[0]:-}" 2500000 "seed-initial-deposit"
entry "repasse vendas"        "${ACCS[0]:-}" 1200000 "seed-sales-batch-01"
entry "conta PF — depósito"   "${ACCS[1]:-}"  800000 "seed-pf-deposit"
entry "poupança — aplicação"  "${ACCS[2]:-}"  500000 "seed-savings-deposit"

hdr "Pagamentos"
PAYS=()
METHODS=(pix card boleto pix card pix boleto card pix card boleto pix card pix boleto)
PAMTS=(129900 4990 250000 34700 98000 1550 67000 42300 19900 81000 5600 30400 152000 7800 22000)
for i in "${!METHODS[@]}"; do
  mk "payment ${METHODS[$i]} R\$$((${PAMTS[$i]}/100))" /api/v1/payments \
    "{\"method\":\"${METHODS[$i]}\",\"amountCents\":${PAMTS[$i]},\"currency\":\"BRL\",\"externalId\":\"ORD-$SLUG-$RUN-$i\",\"idempotencyKey\":\"demo-$SLUG-$RUN-pay-$i\",\"personId\":\"${PERS[$((i % NPERS))]:-}\",\"partnerId\":\"${PART[$((i % NPART))]:-}\"}"
  id=$(jget id); [ -n "$id" ] && PAYS+=("$id")
done
PST=(captured captured captured cancelled failed)
for i in "${!PST[@]}"; do
  [ "$i" -lt "${#PAYS[@]}" ] || continue
  mk "payment status ${PST[$i]}" "/api/v1/payments/${PAYS[$i]}/status" "{\"status\":\"${PST[$i]}\"}"
done

hdr "Terminais e ativos"
ASSETS=()
asset() { # kind serial model partner
  mk "asset $2" /api/v1/assets \
    "{\"kind\":\"$1\",\"serial\":\"$2\",\"model\":\"$3\",\"partnerId\":\"$4\"}"
  id=$(jget id); [ -n "$id" ] && ASSETS+=("$id")
}
asset pos_terminal "SN-A920-0001" "PAX A920"      "${PART[0]:-}"
asset pos_terminal "SN-S910-0042" "PAX S910"      "${PART[1]:-}"
asset pos_terminal "SN-Q80-0177"  "Movidesk Q80"  "${PART[2]:-}"
TERMS=()
terminal() { # label idx partner caps
  mk "terminal $1" /api/v1/terminals \
    "{\"label\":\"$1\",\"assetId\":\"${ASSETS[$2]:-}\",\"partnerId\":\"$3\",\"capabilities\":$4}"
  id=$(jget id); [ -n "$id" ] && TERMS+=("$id")
}
terminal "POS Matriz — Padaria"   0 "${PART[0]:-}" '["card","contactless","pix","qr"]'
terminal "POS Caixa 2 — Mercado"  1 "${PART[1]:-}" '["card","contactless"]'
terminal "POS Delivery — Sabor"   2 "${PART[2]:-}" '["card","pix","qr"]'

hdr "Capturas (POS)"
CAPS=(5990 12350 8800 24900 4300)
for i in "${!CAPS[@]}"; do
  mk "capture R\$$((${CAPS[$i]}/100))" /api/v1/captures \
    "{\"terminalId\":\"${TERMS[0]:-}\",\"method\":\"card\",\"amountCents\":${CAPS[$i]},\"currency\":\"BRL\",\"channel\":\"physical\",\"idempotencyKey\":\"demo-$SLUG-$RUN-cap-$i\",\"personId\":\"${PERS[$((i % NPERS))]:-}\"}"
done

hdr "Links de pagamento"
LINKTOKS=()
link() { # kind amount desc maxuses
  local extra=""
  [ -n "${4:-}" ] && extra="\"maxUses\":$4,"
  mk "link $3" /api/v1/payment-links \
    "{\"kind\":\"$1\",\"amountCents\":$2,\"currency\":\"BRL\",\"description\":\"$3\",${extra}\"partnerId\":\"${PART[0]:-}\"}"
  t=$(jget token); [ -n "$t" ] && LINKTOKS+=("$t")
}
link static    19900  "Cobrança avulsa — serviço de instalação" ""
link recurring 4990   "Assinatura mensal — clube de vantagens"  12
link static    150000 "Pedido #A-1042 — fatura"                 ""
link static    8900   "Doação — campanha solidária"             100
for i in 0 1; do
  [ "$i" -lt "${#LINKTOKS[@]}" ] || continue
  req POST "$GW/api/v1/pay/${LINKTOKS[$i]}" \
    "{\"method\":\"pix\",\"externalId\":\"LINKPAY-$SLUG-$i\",\"idempotencyKey\":\"demo-$SLUG-$RUN-linkpay-$i\"}" 0
  case "$CODE" in
    2*) CREATED=$((CREATED+1)); say "  ${C_G}+${C_0} checkout público link #$((i+1))" ;;
    *)  FAILED=$((FAILED+1)); FAILURES="$FAILURES  /api/v1/pay/* -> HTTP $CODE\n"
        say "  ${C_R}!${C_0} checkout link #$((i+1)) -> HTTP $CODE" ;;
  esac
done

hdr "Recebíveis"
RECS=()
RDUE=("-10 days" "-5 days" "-1 days" "+3 days" "+10 days" "+20 days" "+30 days" "+45 days")
RAMT=(320000 180000 95000 140000 60000 210000 88000 125000)
NPAYS=${#PAYS[@]}; [ "$NPAYS" -eq 0 ] && NPAYS=1
for i in "${!RDUE[@]}"; do
  mk "receivable R\$$((${RAMT[$i]}/100))" /api/v1/receivables \
    "{\"accountId\":\"${ACCS[0]:-}\",\"paymentId\":\"${PAYS[$((i % NPAYS))]:-}\",\"amountCents\":${RAMT[$i]},\"dueDate\":\"$(dts "${RDUE[$i]}")\"}"
  id=$(jget id); [ -n "$id" ] && RECS+=("$id")
done

hdr "Liquidação"
mk "settlement run" /api/v1/settlements/run "{\"upTo\":\"$(dts "-12 hours")\"}"

hdr "Antecipações (simulação)"
# Só recebíveis ainda "scheduled" (vencimento futuro) aceitam antecipação.
for i in 3 6; do
  [ "$i" -lt "${#RECS[@]}" ] || continue
  mk "anticipation" /api/v1/anticipations \
    "{\"receivableId\":\"${RECS[$i]}\",\"requestedCents\":$((RAMT[$i]/2)),\"feeBps\":150}"
done

hdr "Débitos recorrentes"
mk "debit Maria"   /api/v1/recurring-debits "{\"personId\":\"${PERS[4]:-}\",\"amountCents\":4990,\"dayOfMonth\":10}"
mk "debit João"    /api/v1/recurring-debits "{\"personId\":\"${PERS[5]:-}\",\"amountCents\":8990,\"dayOfMonth\":5}"
mk "debit Farmácia" /api/v1/recurring-debits "{\"personId\":\"${PERS[2]:-}\",\"amountCents\":12990,\"dayOfMonth\":1}"

hdr "Pagamentos agendados"
mk "agendamento fornecedor" /api/v1/scheduled-payments \
  "{\"accountId\":\"${ACCS[1]:-}\",\"beneficiary\":\"Fornecedor Silva e Cia\",\"amountCents\":45000,\"scheduledFor\":\"$(dts "+3 days")\"}"
mk "agendamento aluguel" /api/v1/scheduled-payments \
  "{\"accountId\":\"${ACCS[1]:-}\",\"beneficiary\":\"Imobiliária Central\",\"amountCents\":180000,\"scheduledFor\":\"$(dts "+10 days")\"}"

hdr "Planos"
mk "plan Básico"     /api/v1/plans '{"name":"Plano Básico","description":"Conta digital + cartão","monthlyCents":0}'
mk "plan Pro"        /api/v1/plans '{"name":"Plano Pro","description":"Cashback + antecipação","monthlyCents":4990}'
mk "plan Enterprise" /api/v1/plans '{"name":"Plano Enterprise","description":"SLA dedicado + API prioritária","monthlyCents":24990}'

hdr "Marketplace"
mk "offer cashback iFood"     /api/v1/marketplace '{"partnerName":"iFood","title":"Vale R$ 20 em pedidos","category":"alimentacao","priceCents":2000,"available":true}'
mk "offer Uber"               /api/v1/marketplace '{"partnerName":"Uber","title":"R$ 15 em corridas","category":"mobilidade","priceCents":1500,"available":true}'
mk "offer Cinema"             /api/v1/marketplace '{"partnerName":"CineArte","title":"Ingresso 2D","category":"lazer","pointsCost":4500,"available":true}'
mk "offer Livraria"           /api/v1/marketplace '{"partnerName":"Livraria Cultura","title":"Vale R$ 50","category":"educacao","pointsCost":8000,"available":true}'
mk "offer Streaming"          /api/v1/marketplace '{"partnerName":"StreamMax","title":"1 mês premium","category":"streaming","priceCents":3490,"available":false}'

hdr "Pontos"
points() { # person idx points reason
  mk "points $2 ($3)" /api/v1/points \
    "{\"personId\":\"${PERS[$1]:-}\",\"direction\":\"$3\",\"points\":$2,\"reason\":\"$4\"}"
}
points 4 1200 earn  "bônus de boas-vindas"
points 5 3400 earn  "cashback campanha"
points 6 800  earn  "indicação de amigo"
points 4 500  redeem "resgate marketplace"

hdr "Contratos de produtos"
mk "contract seguro"      /api/v1/products/contracts "{\"kind\":\"insurance\",\"personId\":\"${PERS[4]:-}\",\"externalRef\":\"INS-$SLUG-001\",\"premiumCents\":3990}"
mk "contract capitalização" /api/v1/products/contracts "{\"kind\":\"capitalization\",\"personId\":\"${PERS[5]:-}\",\"externalRef\":\"CAP-$SLUG-001\",\"premiumCents\":2000}"
mk "contract crédito"     /api/v1/products/contracts "{\"kind\":\"credit\",\"personId\":\"${PERS[6]:-}\",\"externalRef\":\"CRD-$SLUG-001\"}"

hdr "Notificações"
mk "notification boas-vindas" /api/v1/notifications \
  "{\"channel\":\"email\",\"recipient\":\"$EMAIL\",\"subject\":\"Bem-vindo à Aurora Pay\",\"body\":\"Sua conta demo está pronta.\"}"
mk "notification liquidação" /api/v1/notifications \
  "{\"channel\":\"push\",\"recipient\":\"$EMAIL\",\"subject\":\"Liquidação concluída\",\"body\":\"Os recebíveis vencidos foram liquidados.\"}"

hdr "Manutenção programada"
mk "maintenance" /api/v1/maintenance \
  "{\"title\":\"Atualização do motor de liquidação\",\"startsAt\":\"$(dts "+7 days")\",\"endsAt\":\"$(dts "+7 days +2 hours")\"}"

# --------------------------------------------------------------------
hdr "Resumo"
printf '  criados: %s%d%s   já existiam/idempotentes: %s%d%s   falhas: %s%d%s\n' \
  "$C_G" "$CREATED" "$C_0" "$C_Y" "$SKIPPED" "$C_0" "$C_R" "$FAILED" "$C_0"
if [ -n "$FAILURES" ]; then
  printf '%b' "$FAILURES"
fi
cat <<EOF

  Credenciais:
    provider:  $SLUG (Aurora Pay)
    admin:     $EMAIL / $PW
    extras:    ops@$SLUG.local, fin@$SLUG.local (mesma senha)
  URLs:
    gateway:   $GW
    portal:    $GW/portal/
    superapp:  $GW/app/
EOF
[ "$FAILED" -eq 0 ] || exit 1
say "DEMO-SEED OK"
