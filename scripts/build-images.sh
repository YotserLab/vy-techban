#!/usr/bin/env bash
# build-images.sh — gera as imagens vyms/<svc>:<ver> para TODOS os
# serviços. Necessário apenas em daemons Docker onde o buildkit não
# consegue executar RUN (ver deploy/compose.sandbox.yaml).
#
# Estratégia: compila o binário estático nativamente (CGO_ENABLED=0) e
# monta imagem FROM scratch com COPY apenas — nenhum RUN é executado.
set -euo pipefail
cd "$(dirname "$0")/.."

VER="${1:-$(grep -o '"[0-9][^"]*"' pkg/version/version.go | tr -d '"')}"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

for dir in services/*/; do
  svc=$(basename "$dir")
  echo ">> $svc ($VER)"
  mkdir -p "$WORK/$svc"
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o "$WORK/$svc/service" "./services/$svc/cmd/$svc"
  printf 'FROM scratch\nCOPY service /service\nENTRYPOINT ["/service"]\n' \
    > "$WORK/$svc/Dockerfile"
  docker build -q -t "vyms/$svc:$VER" "$WORK/$svc" >/dev/null
done
echo "images built: vyms/*:$VER"
