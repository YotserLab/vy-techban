# Roadmap — VY TechBan MS

Case de estudo: monólito (`../vy-techban` v0.8.0) → microsserviços
production-oriented → Chaos Engineering.

## Fase A — Fundação ✅

- [x] Repo + go.mod único, `pkg/platform` (env config, slog JSON,
      health/readiness, graceful shutdown, Postgres, NATS, OTel, /metrics).
- [x] 18 skeletons hexagonais via `scripts/new-service.sh`.
- [x] `deploy/compose.yaml`: Postgres (1 banco/serviço), NATS JetStream,
      OTel Collector → Jaeger, Prometheus, Grafana.
- [x] ADRs 001–006, ARCHITECTURE.md.

## Fase B — Borda (vertical slice)

Ordem sugerida — cada item entrega um serviço funcional de ponta a ponta:

- [x] `authn-service`: users, sessões Bearer, bcrypt, MFA TOTP, invites
      (regras portadas de `internal/auth` + `store/invites.go` do monólito;
      migrations próprias no banco `authn`).
- [x] `authz-service`: roles→scopes, grants `account_users`, emissão de
      claims assinadas (JWT HS256, claims `prv`/`prt`/`sid`/`scp`).
- [x] `api-gateway`: roteamento público → serviços por prefixo, allowlist
      pública, JWT validado na borda, `/internal/*` nunca proxeado,
      request-id, status agregado em `/api/v1/platform/status`.
- [x] `provider-service`: providers + partners (raiz de tenancy);
      `authn` resolve slug via REST interno.
- [x] E2E validado: provider → bootstrap user → login no gateway → JWT →
      `/me` e `POST /partners` autenticados → eventos outbox publicados
      no JetStream (streams `*_EVENTS` via `platform.EnsureStream`).

Critério de saída: login no gateway → token → chamada autenticada e
autorizada a `provider-service`, com trace ponta a ponta no Jaeger.
✅ cumprido — Jaeger mostra trace de 5 spans em api-gateway →
authn-service → provider-service para um login real.

- [x] `scripts/e2e-smoke.sh` — fluxo completo automatizado (SMOKE PASS).
- [x] Compose inteiro validado: 6 containers de infra + 18 serviços via
      `deploy/compose.sandbox.yaml` (ver "Ambiente").

Fase B concluída.

## Fase C — Domínio core

- [x] `person-service` (persons, relationships) — CRUD tenant-scoped,
      `UNIQUE(provider_id, document)`, relacionamentos bidirecionais,
      outbox → `person.*` no JetStream; E2E via gateway validado.
- [x] `commercial-service` (representatives, proposals c/ workflow de
      decisão atômico, tariffs versionados multinível, crm_leads c/
      funil de stages) — offers/marketplace ficou em benefits/products
      (escopo `catalog:*`); outbox → `commercial.*`; E2E via gateway.
- [x] `equipment-service` (assets, terminals) — captures ficaram em
      charge-service (são pagamento, não ativo).
- [x] `whitelabel-service` (settings versionadas, provider_refs,
      maintenance_windows).
- [x] `notification-service` — primeiro **consumer** NATS do case:
      durable JetStream consumer via `platform.EnsureConsumer`, Nack em
      falha transiente de persistência para redelivery.

Fase C concluída.

## Fase D — Motor financeiro (sandbox)

- [x] `wallet-service` (accounts, ledger entries — imutável, saldo
      derivado, débito nunca negativa; rotas `/internal/*` para serviços
      irmãos: settlement credita via API, nunca lê o banco).
- [x] `charge-service` (payments sandbox `authorized→captured/
      cancelled/failed`, métodos card/pix/boleto, captures com
      idempotência transacional — replay retorna o mesmo capture).
- [x] `debit-service` (recurring_debits, `day_of_month` 1–28),
      `link-service` (payment_links static/recurring + checkout público
      `POST /api/v1/pay/{token}` sem JWT — allowlist no gateway; cobra
      via charge-service por REST; uso incrementado atomicamente).
- [x] `vault-service` (tokenização sandbox — só token+metadados, nunca
      PAN; Luhn validado).
- [x] `settlement-service` (receivables `scheduled→settled`, runs que
      creditam wallet via REST, reconciliação payments×receivables,
      antecipação simulada com fee/net).
- [x] `audit-service` (consumer de todos os streams `*_EVENTS`, trilha
      imutável — validado: 12+ eventos de 7 streams auditados no E2E).
- [x] `benefits-service` (points/plans/offers marketplace com
      cross-check de person via REST) e `products-service` (seguros,
      capitalização, crédito — adapters determinísticos).

Padrão obrigatório a partir desta fase: **outbox** — mutação + evento na
mesma transação; relay publica no JetStream.

## Fase E — Canais

- [x] Integração completa validada: todos os 18 serviços com domínio,
      roteados pelo gateway, E2E financeiro ponta a ponta (person →
      wallet → charge → capture idempotente → link público → vault →
      debit → receivable → settlement run → saldo creditado →
      reconciliação → trilha de auditoria).
- [x] Bug real corrigido: `platform.RunMigrations` quebrava statements
      em `;` dentro de comentários SQL (falhou no `0002_wallet.sql`) —
      parser agora trata comentários antes de dividir.
- [x] SPA portada do monólito em `web/` — gateway serve o build via
      `WEB_DIR` (mesma origem, sem CORS). Endpoints de canal ainda sem
      serviço renderizam vazio (backlog: backoffice/metrics, catalog,
      campaigns, crm/regional, portal/portfolio, support/tickets,
      platform/modules, notifications/dispatch, marketplace/consents,
      links).
- [x] WebSocket no gateway: `GET /api/v1/realtime?token=` — fan-out de
      eventos NATS por tenant, validado com `wallet.account.created`.
- [x] Circuit breaker/retry padronizados: `platform.ResilientClient`
      (backoff exponencial+jitter, breaker por upstream, métricas
      `vyms_upstream_*`) em todos os clientes de serviço irmão;
      idempotência real no ledger (`payment_id` único) para retentar
      o crédito do settlement com segurança.
- [x] Dashboard Grafana `vyms-overview` provisionado (breakers,
      chamadas internas, Go runtime).
- [x] Split da SPA em 3 frontends (ADR-007): `web/apps/{backoffice,
      portal,superapp}` compartilhando `web/shared/` via alias `@shared`;
      builds separados, deploy combinado no `dist` servido pelo gateway
      (`/` backoffice, `/portal/`, `/app/`); `SessionGate` concentra o
      ciclo de sessão comum.
- [x] Canvas "Malha ao vivo" no backoffice: topologia real + status via
      `/api/v1/platform/status`, eventos NATS animados via WebSocket,
      emulador de fluxos e toggle de falha por nó (ensaio da Fase F).

## Fase F — Kubernetes + Chaos Engineering ✅

- [x] Manifests declarativos estruturados com Kustomize em `deploy/k8s/`
      (namespace `vyms`, config/secrets, infraestrutura completa com
      Postgres 17 e NATS JetStream, e os 18 microsserviços com
      readiness/liveness probes e limits de recursos); suporte a kind/k3s
      via `scripts/k8s-cluster.sh` e alvos `make k8s-up` / `k8s-down`.
- [x] Chaos Mesh integrado com manifestos em `deploy/k8s/chaos/` e runner
      automatizado `scripts/run-chaos.sh` (`make chaos`).
- [x] Experimentos executados e validados:
  - [x] Exp 1 (pod-kill em `person-service`): `api-gateway` isola a falha
        (503 controlado apenas em `/persons`), enquanto demais 17 serviços
        continuam respondendo 200 OK.
  - [x] Exp 2 (network delay de 2s em `authn-service`): `ResilientClient`
        aciona timeout/retries e abre o Circuit Breaker
        (`vyms_upstream_circuit_open`), falhando rapidamente sem esgotar
        recursos do gateway.
  - [x] Exp 3 (perda total de pacotes no NATS): transações de negócio
        persistem localmente via Outbox no Postgres; relay drena toda a fila
        sem perda e com ordem preservada quando o broker restabelece.
  - [x] Exp 4 (partição de Postgres em réplica do `wallet-service`):
        readiness probe (`/readyz`) do pod particionado flipa para 503,
        Kubernetes remove o pod dos Endpoints e tráfego desvia
        automaticamente para réplica saudável (zero 5xx percebido).
- [x] GameDay documentado em `docs/chaos/GAMEDAY.md` com hipóteses,
      métricas, telemetria (Jaeger/Prometheus) e conclusões.
- [x] ADR-008 registrada em `docs/adr/008-kubernetes-e-chaos-mesh.md`.

## Ambiente

- O daemon Docker local não aplica o set padrão de capabilities nem mata
  containers (sandbox). Uso documentado:
  `docker-compose -f deploy/compose.yaml -f deploy/compose.sandbox.yaml up -d`
  - override faz `cap_drop: [ALL]` em tudo (+ caps mínimas no Postgres),
    aponta imagens `vyms/*` locais e remapeia portas conflitantes;
  - `scripts/build-images.sh` gera as imagens scratch (buildkit não roda
    RUN neste daemon — binário estático + `FROM scratch`/`COPY`).
- Stack validada por inteiro neste ambiente: Postgres 17, NATS (-js,
  monitoring :8222), Jaeger, OTel Collector, Prometheus, Grafana e os
  18 serviços — smoke E2E e tracing distribuído funcionando.
- Host de teste tem outros serviços ocupando portas (8080, 18080…); os
  containers são acessíveis também por IP da rede `deploy_default`.

## Decisões abertas

- gRPC interno (ADR-006).
- Sessões: banco `authn` vs cache Redis (avaliar quando houver carga).
- Contract testing entre serviços (OpenAPI diff ou Pact).
