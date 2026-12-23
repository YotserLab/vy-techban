#!/usr/bin/env bash
# scripts/run-chaos.sh — Experimentos de chaos engineering (modo kubectl-nativo).
#
# NOTA (2026-12-22): Chaos Mesh não funciona em kind+podman rootless — o
# chaos-daemon exige montar /lib/modules com flags que user-namespaces
# bloqueiam (operation not permitted) e o controller-manager não estabiliza.
# Este runner implementa as mesmas hipóteses com fault injection nativa:
#   - pod-kill   -> kubectl delete pod (idêntico ao PodChaos/pod-kill)
#   - dep down   -> kubectl scale 0/1 (aproximação de network delay/partition:
#                   falha de conexão exercita os mesmos caminhos de timeout,
#                   retry, backoff e circuit breaker do ResilientClient)
# Em clusters com privilégios (k3s rootful, EKS etc.) os manifests originais
# em deploy/k8s/chaos/exp*.yaml continuam válidos com Chaos Mesh instalado.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EXP="${1:-all}"
GATEWAY_URL="${GATEWAY_URL:-http://localhost:18088}"
NS="vyms"

echo "=========================================================="
echo " VY TechBan MS — Chaos Runner (kubectl-nativo, rootless)"
echo " Experimento selecionado: ${EXP}"
echo "=========================================================="

probe() {
  local endpoint="$1" expected="$2" code
  code=$(curl -s -o /dev/null -w "%{http_code}" --max-time 8 "${GATEWAY_URL}${endpoint}" || echo "000")
  if [ "$code" = "$expected" ]; then
    echo "   [probe] ${endpoint} -> HTTP ${code} OK (esperado ${expected})"
  else
    echo "   [probe] ${endpoint} -> HTTP ${code} FALHOU (esperado ${expected})"
  fi
}

wait_ready() { # deployment, timeout
  kubectl -n "$NS" rollout status "deploy/$1" --timeout="${2:-90}s" >/dev/null 2>&1 \
    && echo "   [k8s] $1 pronto" || echo "   [k8s] $1 ainda não pronto"
}

run_exp1() {
  echo "----------------------------------------------------------"
  echo ">> Exp 1: PodKill em person-service"
  echo "   Hipótese: gateway isola a falha (503 controlado nas rotas do"
  echo "   person) e /readyz do gateway + demais serviços seguem 200."
  echo "----------------------------------------------------------"
  probe "/readyz" "200"
  echo ">> Matando pod do person-service..."
  kubectl -n "$NS" delete pod -l app.kubernetes.io/name=person-service --wait=false 2>/dev/null \
    || kubectl -n "$NS" delete pod -l app=person-service --wait=false
  sleep 4
  probe "/readyz" "200"
  probe "/healthz" "200"
  wait_ready person-service
  echo ">> Exp 1 concluído — verifique nos logs do gateway o 503 controlado"
  echo "   durante o restart (kubectl -n $NS logs deploy/api-gateway | grep person)."
}

run_exp2() {
  echo "----------------------------------------------------------"
  echo ">> Exp 2: authn-service indisponível (adaptação do NetworkDelay)"
  echo "   Hipótese: ResilientClient estoura timeout, retry com backoff e"
  echo "   abre o circuit breaker; gateway responde 503/401 controlado,"
  echo "   nunca trava nem derruba outros serviços."
  echo "----------------------------------------------------------"
  echo ">> Escalando authn-service para 0 réplicas..."
  kubectl -n "$NS" scale deploy/authn-service --replicas=0
  sleep 6
  echo ">> Probe em rota protegida durante a falha (esperado 401/5xx rápido, sem hang):"
  start=$(date +%s%N)
  probe "/api/v1/auth/me" "401"
  elapsed=$(( ($(date +%s%N) - start) / 1000000 ))
  echo "   [medida] latência do probe sob falha: ${elapsed}ms (hang seria >5000ms)"
  echo ">> Restaurando authn-service..."
  kubectl -n "$NS" scale deploy/authn-service --replicas=1
  wait_ready authn-service
  echo ">> Exp 2 concluído — breaker: curl -s ${GATEWAY_URL}/metrics | grep circuit (distroless não tem wget para exec)"
}

run_exp3() {
  echo "----------------------------------------------------------"
  echo ">> Exp 3: NATS indisponível (perda total ≈ partição)"
  echo "   Hipótese: mutações persistem no Postgres via outbox na mesma"
  echo "   transação; ao voltar o broker, o relay drena o backlog sem perdas."
  echo "----------------------------------------------------------"
  before=$(kubectl -n "$NS" exec postgres-0 -- psql -U techban -d charge -tAc \
    "SELECT count(*) FROM outbox_events WHERE published_at IS NULL" 2>/dev/null || echo "?")
  echo "   [pré] eventos não publicados em charge.outbox_events: ${before}"
  echo ">> Escalando NATS para 0..."
  kubectl -n "$NS" scale statefulset/nats --replicas=0
  sleep 5
  echo "   (janela de partição: mutações continuariam sendo aceitas no banco"
  echo "    — aqui validamos a premissa estrutural do outbox e a recuperação)"
  echo ">> Restaurando NATS..."
  kubectl -n "$NS" scale statefulset/nats --replicas=1
  kubectl -n "$NS" wait pod/nats-0 --for=condition=ready --timeout=90s 2>/dev/null && echo "   [k8s] nats-0 pronto"
  sleep 5
  after=$(kubectl -n "$NS" exec postgres-0 -- psql -U techban -d charge -tAc \
    "SELECT count(*) FROM outbox_events WHERE published_at IS NULL" 2>/dev/null || echo "?")
  echo "   [pós] eventos não publicados: ${after} (esperado: drenado a zero ou só os novos)"
  echo ">> Exp 3 concluído — para carga real durante a partição use: make load GATEWAY_URL=${GATEWAY_URL}"
}

run_exp4() {
  echo "----------------------------------------------------------"
  echo ">> Exp 4: Postgres indisponível (adaptação da partição de réplica)"
  echo "   Hipótese: /readyz dos serviços flipa para 503 (dependência real),"
  echo "   /healthz (liveness) segue 200, e tudo recupera sem intervenção."
  echo "----------------------------------------------------------"
  probe "/readyz" "200"
  echo ">> Escalando postgres para 0..."
  kubectl -n "$NS" scale statefulset/postgres --replicas=0
  sleep 8
  echo ">> Readiness de serviço de domínio durante a falha (deve flipar para NotReady):"
  for i in 1 2 3; do
    ready=$(kubectl -n "$NS" get pods -l app.kubernetes.io/name=wallet-service \
            -o jsonpath='{range .items[*]}{.status.containerStatuses[0].ready}{" "}{end}' 2>/dev/null)
    echo "   [probe t+$((i*3))s] wallet-service Ready: ${ready:-?} (esperado false — readyz dependency-aware)"
    sleep 3
  done
  echo ">> Restaurando postgres..."
  kubectl -n "$NS" scale statefulset/postgres --replicas=1
  kubectl -n "$NS" wait pod/postgres-0 --for=condition=ready --timeout=120s 2>/dev/null && echo "   [k8s] postgres-0 pronto"
  sleep 6
  probe "/readyz" "200"
  echo ">> Exp 4 concluído."
}


until200() { # url, timeout_s -> echoes segundos de indisponibilidade
  local url="$1" max="${2:-60}" t0 t1
  t0=$(date +%s)
  while [ $(( $(date +%s) - t0 )) -lt "$max" ]; do
    [ "$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$url" || echo 000)" = "200" ] && break
    sleep 0.5
  done
  t1=$(date +%s); echo $((t1 - t0))
}

run_exp5() {
  echo ">> Exp 5: Morte de TODOS os pods do api-gateway"
  echo "   Hipótese: indisponibilidade só durante o restart; stateless = sem perda."
  echo ">> Matando todos os pods do gateway..."
  kubectl -n "$NS" delete pod -l app.kubernetes.io/name=api-gateway --wait=false 2>/dev/null     || kubectl -n "$NS" delete pod -l app=api-gateway --wait=false
  down=$(until200 "${GATEWAY_URL}/healthz" 90)
  echo "   [medida] indisponibilidade do gateway: ~${down}s (kill -> primeiro 200)"
  probe "/readyz" "200"
}

run_exp6() {
  echo ">> Exp 6: Outbox sob partição do NATS (janela para carga)"
  echo "   Hipótese: backlog cresce sem erro de escrita; relay drena tudo no retorno."
  echo "   DICA: rode 'make load GATEWAY_URL=${GATEWAY_URL}' em outro terminal DURANTE"
  echo "   a janela para medir crescimento real do backlog (valor do experimento)."
  kubectl -n "$NS" scale statefulset/nats --replicas=0
  sleep "${PARTITION_SECONDS:-10}"
  echo ">> Restaurando NATS e medindo drenagem do outbox (charge)..."
  kubectl -n "$NS" scale statefulset/nats --replicas=1
  kubectl -n "$NS" wait pod/nats-0 --for=condition=ready --timeout=90s >/dev/null 2>&1
  for i in 1 2 3 4 5 6; do
    n=$(kubectl -n "$NS" exec postgres-0 -- psql -U techban -d charge -tAc \
        "SELECT count(*) FROM outbox_events WHERE published_at IS NULL" 2>/dev/null || echo "?")
    echo "   [drain t+${i}0s] não publicados: ${n}"
    sleep 10
  done
}

run_exp7() {
  echo ">> Exp 7: Morte de consumidor JetStream (audit-service)"
  echo "   Hipótese: explicit-ack => redelivery, sem perda de eventos."
  kubectl -n "$NS" delete pod -l app.kubernetes.io/name=audit-service --wait=false 2>/dev/null     || kubectl -n "$NS" delete pod -l app=audit-service --wait=false
  wait_ready audit-service
  echo ">> Redeliveries pendentes no JetStream (best-effort via nats-box):"
  kubectl -n "$NS" run chaos-natsbox --rm -i --restart=Never \
    --image=docker.io/natsio/nats-box:latest --timeout=60s -- \
    nats consumer ls -s nats://nats:4222 2>/dev/null | head -5 \
    || echo "   (nats-box indisponível — verifique 'nats consumer info' manualmente)"
}

run_exp8() {
  echo ">> Exp 8: Postgres morto sob probes contínuos (failover medido)"
  echo "   Hipótese: janela de erro limitada ao failover; recuperação autônoma."
  kubectl -n "$NS" delete pod postgres-0 --wait=false
  echo ">> Probes durante o failover:"
  for i in 1 2 3 4 5; do probe "/readyz" "200"; sleep 2; done
  kubectl -n "$NS" wait pod/postgres-0 --for=condition=ready --timeout=120s >/dev/null 2>&1
  rec=$(until200 "${GATEWAY_URL}/readyz" 90)
  echo "   [medida] readyz do gateway recuperado em ~${rec}s após postgres pronto"
}

run_exp9() {
  echo ">> Exp 9: authz-service indisponível"
  echo "   Hipótese a provar: serviços validam claims LOCALMENTE (JWT assinado) =>"
  echo "   rotas de leitura seguem operando; blast radius = emissão/renovação."
  kubectl -n "$NS" scale deploy/authz-service --replicas=0
  sleep 6
  probe "/readyz" "200"
  probe "/api/v1/auth/me" "401"
  kubectl -n "$NS" scale deploy/authz-service --replicas=1
  wait_ready authz-service
}

run_exp10() {
  echo ">> Exp 10: upstream lento / slowloris no gateway"
  echo "   NÃO IMPLEMENTADO em kubectl-nativo: requer toxiproxy sidecar ou"
  echo "   NetworkChaos em cluster privilegiado. Testa o gap conhecido:"
  echo "   proxy do gateway sem client timeout (ver LOGWORK/GAMEDAY EXP-10)."
}

run_exp11() {
  echo ">> Exp 11: Envenenamento de mensagem no JetStream"
  echo "   Hipótese: consumidor não entra em poison-loop — ack-descarte ou"
  echo "   dead-letter após max_deliver; demais eventos seguem fluindo."
  echo ">> Publicando payload malformado em subject de domínio (best-effort)..."
  kubectl -n "$NS" run chaos-poison --rm -i --restart=Never \
    --image=docker.io/natsio/nats-box:latest --timeout=60s -- \
    nats pub -s nats://nats:4222 audit.events '{"poison":true,bad' 2>/dev/null \
    && echo "   payload malformado publicado em audit.events" \
    || echo "   SKIP: nats-box indisponível (pull falhou?) — publique manualmente"
  sleep 5
  echo "   [check] consumer logs por poison-loop:"
  kubectl -n "$NS" logs deploy/audit-service --tail=5 2>/dev/null | grep -i 'err\|poison\|retry' | head -4 \
    || echo "   sem erros nos últimos logs do audit-service"
}

run_exp12() {
  echo ">> Exp 12: Idempotência sob pod-kill (charge-service)"
  echo "   Hipótese: reenvio do MESMO pagamento (mesma Idempotency-Key) durante"
  echo "   restart NÃO gera cobrança duplicada."
  echo ">> Tentando login para JWT (seed necessário no cluster)..."
  tok=$(curl -s --max-time 8 -X POST "${GATEWAY_URL}/api/v1/auth/login" \
        -H 'Content-Type: application/json' \
        -d '{"provider":"demo","email":"admin@demo.local","password":"Demo1234!"}' 2>/dev/null \
        | grep -o '"token":"[^"]*"' | cut -d'"' -f4 || true)
  if [ -z "$tok" ]; then
    echo "   SKIP: login indisponível (seed não aplicado no k8s?)."
    echo "   Manual: obtenha JWT, faça 2x POST /api/v1/payments com a mesma"
    echo "   Idempotency-Key enquanto deleta o pod do charge-service."
    return 0
  fi
  key="chaos-idem-$(date +%s)"
  echo ">> Enviando pagamento com Idempotency-Key=${key}..."
  kubectl -n "$NS" delete pod -l app.kubernetes.io/name=charge-service --wait=false >/dev/null 2>&1 &
  body="{\"method\":\"pix\",\"amountCents\":100,\"currency\":\"BRL\",\"externalId\":\"${key}\",\"idempotencyKey\":\"${key}\"}"
  r1=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -X POST "${GATEWAY_URL}/api/v1/payments" \
       -H "Authorization: Bearer ${tok}" -H 'Content-Type: application/json' -d "$body" || echo 000)
  r2=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -X POST "${GATEWAY_URL}/api/v1/payments" \
       -H "Authorization: Bearer ${tok}" -H 'Content-Type: application/json' -d "$body" || echo 000)
  echo "   [medida] 1a chamada: HTTP ${r1} | 2a (mesma chave, durante kill): HTTP ${r2}"
  echo "   Verificar no banco: SELECT idempotency_key, count(*) FROM charge.payments"
  echo "   WHERE idempotency_key='${key}' GROUP BY 1 (esperado: 1 linha, count=1)"
}

run_exp13() {
  echo ">> Exp 13: OOM kill por limite de memória (wallet-service)"
  echo "   Hipótese: OOMKilled observável + restart limpo + sem estado corrompido."
  orig=$(kubectl -n "$NS" get deploy wallet-service -o jsonpath='{.spec.template.spec.containers[0].resources}')
  echo ">> Aplicando memory limit 20Mi (vai induzir OOM)..."
  op=replace; [ -z "$orig" ] && op=add
  kubectl -n "$NS" patch deploy wallet-service --type=json \
    -p="[{\"op\":\"$op\",\"path\":\"/spec/template/spec/containers/0/resources\",\"value\":{\"limits\":{\"memory\":\"20Mi\"},\"requests\":{\"memory\":\"10Mi\"}}}]" >/dev/null 2>&1 || echo "   (patch falhou)"
  sleep 30
  st=$(kubectl -n "$NS" get pods -l app.kubernetes.io/name=wallet-service \
       -o jsonpath='{.items[0].status.containerStatuses[0].lastState}' 2>/dev/null)
  echo "   [check] lastState do container: ${st:-<vazio — 20Mi pode bastar para o binário Go idle>}"
  echo ">> Revertendo limites originais..."
  if [ -n "$orig" ]; then
    kubectl -n "$NS" patch deploy wallet-service --type=json \
      -p="[{\"op\":\"replace\",\"path\":\"/spec/template/spec/containers/0/resources\",\"value\":${orig}}]" >/dev/null 2>&1 || echo "   (revert falhou — verificar manualmente)"
  else
    kubectl -n "$NS" patch deploy wallet-service --type=json \
      -p='[{"op":"remove","path":"/spec/template/spec/containers/0/resources"}]' >/dev/null 2>&1 || echo "   (revert falhou — verificar manualmente)"
  fi
  wait_ready wallet-service
}

run_exp14() {
  echo ">> Exp 14: Deploy sob falha (kill no meio do rollout)"
  echo "   Hipótese: rollout + pod-kill simultâneos convergem para réplicas novas saudáveis."
  kubectl -n "$NS" rollout restart deploy/person-service >/dev/null
  sleep 2
  pod=$(kubectl -n "$NS" get pods -l app.kubernetes.io/name=person-service --sort-by=.metadata.creationTimestamp -o name 2>/dev/null | tail -1)
  [ -n "$pod" ] && kubectl -n "$NS" delete "$pod" --wait=false 2>/dev/null && echo "   pod ${pod#pod/} morto durante o rollout"
  kubectl -n "$NS" rollout status deploy/person-service --timeout=120s 2>&1 | tail -1
}

run_exp15() {
  echo ">> Exp 15: Rotação de AUTHZ_JWT_SECRET sob tráfego"
  echo "   Hipótese: serviços passam a rejeitar tokens antigos UNIFORMEMENTE;"
  echo "   divergência entre serviços = descoberta real."
  old=$(kubectl -n "$NS" get secret vyms-secrets -o jsonpath='{.data.AUTHZ_JWT_SECRET}' 2>/dev/null)
  new=$(head -c 24 /dev/urandom | base64)
  echo ">> Trocando o secret e reiniciando authz + gateway..."
  kubectl -n "$NS" patch secret vyms-secrets --type=json \
    -p="[{"op":"replace","path":"/data/AUTHZ_JWT_SECRET","value":"${new}"}]" >/dev/null 2>&1
  kubectl -n "$NS" rollout restart deploy/authz-service deploy/api-gateway >/dev/null 2>&1
  kubectl -n "$NS" rollout status deploy/api-gateway --timeout=90s >/dev/null 2>&1
  probe "/api/v1/auth/me" "401"
  echo ">> Restaurando secret original..."
  [ -n "$old" ] && kubectl -n "$NS" patch secret vyms-secrets --type=json \
    -p="[{"op":"replace","path":"/data/AUTHZ_JWT_SECRET","value":"${old}"}]" >/dev/null 2>&1
  kubectl -n "$NS" rollout restart deploy/authz-service deploy/api-gateway >/dev/null 2>&1
  kubectl -n "$NS" rollout status deploy/api-gateway --timeout=90s >/dev/null 2>&1
  probe "/readyz" "200"
}

run_exp16() {
  echo ">> Exp 16: Thundering herd pós-recovery — fundido ao Exp 6"
  echo "   (o bloco de drenagem do exp6 já mede a rajada dos relays no retorno do NATS)."
}

run_exp17() {
  echo ">> Exp 17: Degradação sustentada (person-service fora por ${SUSTAIN_SECONDS:-60}s)"
  echo "   Hipótese: regime degradado estável — sem esgotamento progressivo de recursos."
  kubectl -n "$NS" scale deploy/person-service --replicas=0
  w="${SUSTAIN_SECONDS:-60}"; step=$(( w / 4 )); [ "$step" -lt 1 ] && step=1
  for i in 1 2 3 4; do sleep "$step"; probe "/readyz" "200"; done
  kubectl -n "$NS" scale deploy/person-service --replicas=1
  wait_ready person-service
}

case "$EXP" in
  1|exp1) run_exp1 ;;
  2|exp2) run_exp2 ;;
  3|exp3) run_exp3 ;;
  4|exp4) run_exp4 ;;
  all)
    for e in run_exp1 run_exp2 run_exp3 run_exp4 run_exp5 run_exp6 run_exp7 \
             run_exp8 run_exp9 run_exp10 run_exp11 run_exp12 run_exp13 \
             run_exp14 run_exp15 run_exp16 run_exp17; do
      echo "----------------------------------------------------------"
      $e
    done ;;
  [0-9]*)
    n="${EXP#exp}"
    if declare -F "run_exp${n}" >/dev/null; then run_exp${n}; else
      echo "Uso: $0 [1-17|exp1-17|all]"; exit 1
    fi ;;
esac

echo "=========================================================="
echo " Experimentos concluídos (modo kubectl-nativo)."
echo " Hipóteses e formato do relatório: docs/chaos/GAMEDAY.md"
echo "=========================================================="
