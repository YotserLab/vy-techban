# VY TechBan — Microsserviços

Reimplementação do VY TechBan como arquitetura de microsserviços escalável e
orientada a produção. Case de estudo: o monólito modular em
`../vy-techban` serve como referência de regras de negócio; este repo é
escrito do zero.

## Objetivos do case

1. Arquitetura em 4 camadas conforme a arquitetura de referência
   (canais → borda → domínio → dados/liquidação).
2. Cada serviço segue arquitetura hexagonal (ports & adapters).
3. PostgreSQL com um banco por serviço (isolamento físico de tenant).
4. Comunicação assíncrona via NATS JetStream; REST para consultas síncronas.
5. Observabilidade completa: OpenTelemetry, Prometheus, Grafana, Jaeger.
6. Fase final: Chaos Engineering sobre Kubernetes (Chaos Mesh).

## Layout

```
services/<name>/          # um binário por serviço, hexagonal
  cmd/<name>/main.go
  internal/domain/        # entidades + regras puras
  internal/ports/         # interfaces (driving + driven)
  internal/adapters/
    httpapi/              # adapter de entrada REST
    nats/                 # adapter de entrada/saída de eventos
    postgres/             # adapter de saída de persistência
pkg/platform/             # config, logging, health, nats, otel
deploy/compose.yaml       # infra de desenvolvimento
docs/                     # arquitetura, ADRs, roadmap
```

## Comandos

```bash
make infra       # sobe Postgres + NATS + stack de observabilidade
make services    # sobe todos os serviços (compose)
make build       # compila todos os binários
make test        # go test ./...
make lint        # go vet ./... + gofmt -l
make new-service NAME=foo  # scaffolding hexagonal de um novo serviço
```

## Estado

Fase de fundação: skeletons + infra. Regras de negócio ainda não portadas —
ver `docs/ROADMAP.md`.
