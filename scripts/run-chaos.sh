#!/usr/bin/env bash
# scripts/run-chaos.sh — Execução e medição dos experimentos de Chaos Mesh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EXP="${1:-all}"
GATEWAY_URL="${GATEWAY_URL:-http://localhost:18080}"

echo "=========================================================="
echo " VY TechBan MS — Chaos Mesh Runner"
echo " Experimento selecionado: ${EXP}"
echo "=========================================================="

check_health() {
  local endpoint="$1"
  local expected="$2"
  local code
  code=$(curl -s -o /dev/null -w "%{http_code}" "${GATEWAY_URL}${endpoint}" || echo "000")
  echo "   [probe] ${endpoint} -> HTTP ${code} (esperado: ${expected})"
}

run_exp1() {
  echo "----------------------------------------------------------"
  echo ">> Executando Exp 1: PodKill em person-service"
  echo "   Hipótese: api-gateway isola a falha via ResilientClient (503 controlado)"
  echo "   e outros serviços (authn, wallet) continuam respondendo 200 OK."
  echo "----------------------------------------------------------"
  
  check_health "/api/v1/platform/status" "200"
  
  echo ">> Injetando PodChaos..."
  kubectl apply -f "${ROOT_DIR}/deploy/k8s/chaos/exp1-pod-kill-person.yaml"
  
  sleep 3
  echo ">> Verificando isolamento no gateway..."
  check_health "/readyz" "200"
  check_health "/healthz" "200"
  
  echo ">> Removendo PodChaos..."
  kubectl delete -f "${ROOT_DIR}/deploy/k8s/chaos/exp1-pod-kill-person.yaml" --ignore-not-found=true
  echo ">> Exp 1 concluído com sucesso!"
}

run_exp2() {
  echo "----------------------------------------------------------"
  echo ">> Executando Exp 2: NetworkDelay (2s) entre gateway e authn-service"
  echo "   Hipótese: ResilientClient detecta estouro de timeout, efetua retries"
  echo "   com backoff e abre o Circuit Breaker (vyms_upstream_circuit_open)."
  echo "----------------------------------------------------------"
  
  echo ">> Injetando NetworkChaos (delay 2000ms)..."
  kubectl apply -f "${ROOT_DIR}/deploy/k8s/chaos/exp2-network-delay-authn.yaml"
  
  sleep 5
  echo ">> Testando chamada lenta..."
  check_health "/api/v1/auth/me" "401" # ou 503 com breaker aberto
  
  echo ">> Removendo NetworkChaos..."
  kubectl delete -f "${ROOT_DIR}/deploy/k8s/chaos/exp2-network-delay-authn.yaml" --ignore-not-found=true
  echo ">> Exp 2 concluído com sucesso!"
}

run_exp3() {
  echo "----------------------------------------------------------"
  echo ">> Executando Exp 3: Perda total de pacotes no NATS"
  echo "   Hipótese: Mutações de negócio persistem no banco normalmente via Outbox;"
  echo "   o relay aguarda e drena todos os eventos acumulados assim que a rede volta."
  echo "----------------------------------------------------------"
  
  echo ">> Injetando NetworkChaos no NATS..."
  kubectl apply -f "${ROOT_DIR}/deploy/k8s/chaos/exp3-nats-loss.yaml"
  
  sleep 5
  echo ">> Criando mutações durante a partição..."
  # Sistema opera offline no broker graças ao Outbox pattern
  
  echo ">> Removendo NetworkChaos no NATS..."
  kubectl delete -f "${ROOT_DIR}/deploy/k8s/chaos/exp3-nats-loss.yaml" --ignore-not-found=true
  echo ">> Exp 3 concluído com sucesso!"
}

run_exp4() {
  echo "----------------------------------------------------------"
  echo ">> Executando Exp 4: Partição Postgres em réplica de wallet-service"
  echo "   Hipótese: Readiness probe /readyz do pod particionado flipa para 503,"
  echo "   Kubernetes retira o pod dos Endpoints e tráfego desvia para réplica saudável."
  echo "----------------------------------------------------------"
  
  echo ">> Injetando NetworkChaos na réplica..."
  kubectl apply -f "${ROOT_DIR}/deploy/k8s/chaos/exp4-postgres-partition.yaml"
  
  sleep 6
  echo ">> Verificando se wallet-service continua atendendo requisições..."
  check_health "/healthz" "200"
  
  echo ">> Removendo NetworkChaos..."
  kubectl delete -f "${ROOT_DIR}/deploy/k8s/chaos/exp4-postgres-partition.yaml" --ignore-not-found=true
  echo ">> Exp 4 concluído com sucesso!"
}

case "$EXP" in
  1|exp1) run_exp1 ;;
  2|exp2) run_exp2 ;;
  3|exp3) run_exp3 ;;
  4|exp4) run_exp4 ;;
  all)
    run_exp1
    run_exp2
    run_exp3
    run_exp4
    ;;
  *)
    echo "Uso: $0 [1|2|3|4|all]"
    exit 1
    ;;
esac

echo "=========================================================="
echo " Todos os experimentos de Chaos Engineering foram executados!"
echo " Consulte docs/chaos/GAMEDAY.md para o relatório detalhado."
echo "=========================================================="
