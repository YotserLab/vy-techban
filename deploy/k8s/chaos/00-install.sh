#!/usr/bin/env bash
# 00-install.sh — Instala o Chaos Mesh no cluster Kubernetes (kind/k3s)
set -euo pipefail

echo "==> Instalando Chaos Mesh no cluster..."

# Verifica se helm está instalado, senão usa manifesto curl
if command -v helm &>/dev/null && helm version &>/dev/null 2>&1; then
  echo ">> Usando Helm..."
  helm repo add chaos-mesh https://charts.chaos-mesh.org || true
  helm repo update
  helm upgrade --install chaos-mesh chaos-mesh/chaos-mesh \
    --namespace=chaos-mesh \
    --create-namespace \
    --set chaosDaemon.runtime=containerd \
    --set chaosDaemon.socketPath=/run/containerd/containerd.sock
else
  echo ">> Usando manifesto oficial via curl..."
  curl -sSL https://mirrors.chaos-mesh.org/v2.6.2/install.sh | bash -s -- -r containerd
fi

echo ">> Aguardando Chaos Mesh controller-manager..."
kubectl wait --namespace chaos-mesh --for=condition=ready pod -l app.kubernetes.io/component=controller-manager --timeout=120s || true

echo "==> Chaos Mesh instalado com sucesso!"
