# VY TechBan MS — Instruções para Agentes

## Fonte de verdade

- `docs/ARCHITECTURE.md` — catálogo de serviços, fronteiras e padrões de
  comunicação. Leia antes de criar ou alterar serviços.
- `docs/adr/` — decisões arquiteturais. Trocar stack, broker, estratégia de
  dados ou granularidade exige ADR nova aprovada por humano.
- `docs/ROADMAP.md` — fases e ordem de implementação.
- `../vy-techban` (monólito) é referência de regras de negócio — nunca copie
  acoplamentos dele; porte a regra, não a estrutura.

## Produto

VY TechBan, inspirado em plataformas de pagamento unificadas.
Este repo é um **case de estudo** de microsserviços production-oriented:
o objetivo é uma arquitetura correta e observável, não atalhos de MVP.

## Stack (fixa)

- **Linguagem:** Go (última estável), `net/http`, `log/slog`, `database/sql`.
- **Banco:** PostgreSQL (`pgx` ou `database/sql`+driver), **um banco por
  serviço**; migrations por serviço com goose.
- **Mensageria:** NATS JetStream — eventos de domínio e comandos assíncronos.
- **Observabilidade:** OpenTelemetry (traces), Prometheus (métricas),
  Grafana, Jaeger; logs estruturados JSON via slog.
- **Orquestração:** podman-compose em dev; Kubernetes (k3s/kind) na fase de
  Chaos Engineering (Chaos Mesh).
- **Frontend:** canais (backoffice/portal/superapp) serão portados do
  monólito em fase posterior; a referência funcional é `../vy-techban/web`.

## Regras de arquitetura

1. Todo serviço é hexagonal: `domain` (puro) → `ports` (interfaces) →
   `adapters` (httpapi, postgres, nats). Domínio nunca importa adapter.
2. Dependências montadas em `cmd/<svc>/main.go`. Proibido singleton global.
3. Serviços nunca leem o banco de outro serviço. Dados compartilhados só
   via API (REST) ou evento (NATS).
4. Toda mutação publica evento de domínio via outbox na mesma transação.
5. Autenticação/autorização: gateway valida sessão via `authn-service`;
   checagem de escopo usa claims assinadas emitidas por `authz-service`;
   nenhum serviço confia em header de identidade forjável pelo cliente.
6. Tenant (`provider_id`) é obrigatório em toda tabela de domínio e em
   todo evento.
7. Nunca armazene dados de cartão; tokenização só via `vault-service`.
8. Sandbox: nenhum adapter chama rede externa real; integrações reais
   exigem contrato + credenciais + homologação (igual ao monólito).

## Resiliência (production-oriented)

- Todo cliente externo (DB, NATS, serviço irmão) com timeout explícito,
  retry com backoff exponencial e circuit breaker onde fizer sentido.
- Health endpoints: `/healthz` (liveness) e `/readyz` (readiness,
  verifica dependências) em todo serviço.
- Graceful shutdown: drain de conexões HTTP e NATS em SIGTERM.
- Handlers idempotentes onde a operação for retentável.

## Convenções

- Código em inglês (identificadores, comentários, GoDoc, logs).
- Documentação e commits em pt-BR; commits em Conventional Commits,
  sem assinatura de coautoria automática.
- Não fazer deploy/publicação sem solicitação explícita.
- Este projeto deve ter e manter uma versão no app (`pkg/version`).

## Antes de considerar uma tarefa concluída

- `make lint` e `make test` passando.
- Migrations novas aplicáveis e reversíveis.
- Serviço novo: `make services` sobe saudável (`/healthz` + `/readyz`).
- Docs (`ARCHITECTURE.md`, ROADMAP) atualizadas quando pertinente.

## vy-spec protocol (mandatory)
For a new app or large feature, DO NOT write code before the spec passes the gate.
1. Read `../../../IDEs/skills/vy-spec/SKILL.md` and follow the flow (`/vy-spec new`: short interview -> YAML spec in `spec/` -> review -> plan).
2. Gate: `python ../../../IDEs/skills/vy-spec/scripts/check.py check` must finish with OK. Before coding: `check --plan`.
3. Changing an existing spec: use `/vy-spec change <description>` when the impact is unclear, or `python ../../../IDEs/skills/vy-spec/scripts/check.py feature <name>` when the scope is already known; update the domains, then `check`.
4. Implement (`/vy-spec implement`): `python ../../../IDEs/skills/vy-spec/scripts/check.py next --start`, code + tests citing the rule IDs (e.g. `ORD-R01`), `python ../../../IDEs/skills/vy-spec/scripts/check.py done T01`, repeat.
5. At the end: `python ../../../IDEs/skills/vy-spec/scripts/check.py finish` must print FINISHED. Behavior changed? Update the spec first.
6. If the project keeps a `LOGWORK.md`: append durable findings (deviations, spec fixes mid-loop) when a task group ends, and the final entry after `finish` — cite IDs only, do not repeat what `spec/` already records. Update `HANDOFF.md` if it exists.
7. Lost? `python ../../../IDEs/skills/vy-spec/scripts/check.py status` shows where the project is and the next step.
Small bugfixes and visual tweaks do not need a spec.
