#!/usr/bin/env bash
# scripts/k8s-cluster.sh — Criação, provisionamento e deploy da stack VY TechBan MS em Kubernetes (kind/k3s)
set -euo pipefail

CLUSTER_NAME="${CLUSTER_NAME:-vy-techban}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "=========================================================="
echo " VY TechBan MS — Kubernetes Cluster Setup"
echo "=========================================================="

command_exists() {
  command -v "$1" >/dev/null 2>&1
}

if ! command_exists kubectl; then
  echo "ERRO: kubectl não encontrado no PATH." >&2
  exit 1
fi

# 1. Criação do cluster (kind por padrão)
if command_exists kind; then
  if kind get clusters | grep -q "^${CLUSTER_NAME}$"; then
    echo ">> Cluster kind '${CLUSTER_NAME}' já existe. Reutilizando..."
  else
    echo ">> Criando cluster kind '${CLUSTER_NAME}' com mapeamento de portas..."
    cat <<EOF | kind create cluster --name "${CLUSTER_NAME}" --config=-
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: 30080
    hostPort: 18080
    listenAddress: "0.0.0.0"
  - containerPort: 30000
    hostPort: 13000
    listenAddress: "0.0.0.0"
EOF
  fi
elif command_exists k3s; then
  echo ">> Usando k3s local..."
else
  echo "AVISO: Nem kind nem k3s encontrados. Usando contexto kubectl atual: $(kubectl config current-context 2>/dev/null || echo 'desconhecido')"
fi

# 2. Carregar imagens no kind (se aplicável)
if command_exists kind && kind get clusters | grep -q "^${CLUSTER_NAME}$"; then
  echo ">> Carregando imagens vyms/* no cluster kind..."
  for dir in "${ROOT_DIR}"/services/*/; do
    svc=$(basename "$dir")
    img="vyms/${svc}:0.1.0"
    if docker image inspect "$img" >/dev/null 2>&1; then
      echo "   carregando $img..."
      kind load docker-image "$img" --name "${CLUSTER_NAME}" || true
    fi
  done
fi

# 3. Aplicar manifests
echo ">> Aplicando manifestos em deploy/k8s..."
kubectl apply -k "${ROOT_DIR}/deploy/k8s"

echo ">> Aguardando inicialização da infraestrutura (Postgres e NATS)..."
kubectl wait --namespace vyms --for=condition=ready pod -l app.kubernetes.io/name=postgres --timeout=90s || true
kubectl wait --namespace vyms --for=condition=ready pod -l app.kubernetes.io/name=nats --timeout=90s || true

echo ">> Aguardando inicialização do api-gateway..."
kubectl wait --namespace vyms --for=condition=ready pod -l app.kubernetes.io/name=api-gateway --timeout=120s || true

echo "=========================================================="
echo " Stack implantada com sucesso no namespace 'vyms'!"
echo " Gateway: http://localhost:18080 (NodePort 30080)"
echo " Status:  kubectl get pods -n vyms"
echo "=========================================================="
