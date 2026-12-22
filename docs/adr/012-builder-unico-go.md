# ADR-012: Builder único com cache compartilhado de Go

## Status
Aceito — 2026-12-22

## Contexto
`make dev` saturava a CPU do host por minutos: o podman-compose builda as
18 imagens de serviço em paralelo e cada uma compilava as mesmas
dependências de `pkg/` — 18 compilações redundantes por mudança de código.
O contexto de build ainda arrastava `bin/` (centenas de MB) e `web/` para
cada um dos 18 builds, pois não havia `.dockerignore`.

## Decisão
1. `deploy/Dockerfile` passa a ter **builder stage único e idêntico para
   todos os serviços**: copia `pkg/` e `services/` inteiros e compila tudo
   com uma só invocação `go build -o /out/ ./services/...`, que compila
   cada pacote de `pkg/` uma única vez para todos os binários.
2. Cache mounts (`/go/pkg/mod`, `/root/.cache/go-build`) tornam o rebuild
   incremental mesmo quando o layer cache fura.
3. `Makefile services` pré-aquece com **um build serial** (`api-gateway`);
   os 17 builds paralelos seguintes do compose só executam o stage final
   (cópia do binário) porque o layer cache do buildah já está quente.
4. `.dockerignore` limita o contexto ao que o Dockerfile copia.
5. A imagem final continua distroless + nonroot, inalterada.

## Consequências
- Medido no host: build completo a frio ~25s (todos os serviços numa única
  compilação); `make services` end-to-end com rebuild ~23s; rebuild
  incremental após mudança em um serviço ~12s. Antes: minutos com todos os
  cores a 100%.
- Rodada paralela sem pré-aquecimento (`podman-compose up --build` direto,
  fora do Makefile) pode duplicar o primeiro build — usar sempre
  `make services`/`make dev`.
- O layer cache é por hash de conteúdo: editar qualquer arquivo em `pkg/`
  ou `services/` recompila uma vez no pré-aquecimento e os demais serviços
  herdam o layer — o custo de uma mudança é O(1) compilação, não O(18).
