#!/usr/bin/env bash
# scripts/k8s-cluster.sh — Criação, provisionamento e deploy da stack VY TechBan MS em Kubernetes (kind/k3s)
set -euo pipefail

CLUSTER_NAME="${CLUSTER_NAME:-vy-techban}"
export KIND_EXPERIMENTAL_PROVIDER=podman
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
  if podman container inspect "${CLUSTER_NAME}-control-plane" >/dev/null 2>&1; then
    echo ">> Cluster kind '${CLUSTER_NAME}' já existe. Reutilizando..."
  else
    echo ">> Criando cluster kind '${CLUSTER_NAME}' com mapeamento de portas..."
    cat <<EOF | KIND_EXPERIMENTAL_PROVIDER=podman kind create cluster --name "${CLUSTER_NAME}" --config=-
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: 30080
    hostPort: 18088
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

# 2. Carregar imagens no kind (se aplicável). Os manifests esperam
# vyms/<svc>:0.1.0; as imagens do compose saem como deploy_<svc>:latest —
# retag + load via podman (provider kind podman).
if command_exists kind && podman container inspect "${CLUSTER_NAME}-control-plane" >/dev/null 2>&1; then
  echo ">> Retaguando e carregando imagens vyms/* no cluster kind (archive)..."
  imgs=""
  for dir in "${ROOT_DIR}"/services/*/; do
    svc=$(basename "$dir")
    src="localhost/deploy_${svc}:latest"
    img="localhost/vyms/${svc}:0.1.0"
    if podman image inspect "$src" >/dev/null 2>&1; then
      podman tag "$src" "$img" 2>/dev/null || true
      imgs="$imgs $img"
    else
      echo "   AVISO: $src ausente — rode 'make services' antes" >&2
    fi
  done
  # ATENCAO: carregar um archive unico com as 18 imagens corrompe o import —
  # o containerd deduplica imagens com camadas compartilhadas e todos os pods
  # acabam rodando o MESMO binario (diagnosticado em 2026-12-22: todo pod era
  # api-gateway). O caminho correto no rootless e um archive por imagem.
  if [ -n "$imgs" ]; then
    tmp=$(mktemp -d)
    for img in $imgs; do
      svc="${img##*/}"; svc="${svc%%:*}"
      podman save "$img" -o "$tmp/one.tar" 2>/dev/null
      kind load image-archive "$tmp/one.tar" --name "${CLUSTER_NAME}" >/dev/null 2>&1         && echo "   carregada: ${svc}" || echo "   FALHA ao carregar: ${svc}" >&2
    done
    rm -rf "$tmp"
  fi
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
echo " Gateway: http://localhost:18088 (NodePort 30080)"
echo " Status:  kubectl get pods -n vyms"
echo "=========================================================="
