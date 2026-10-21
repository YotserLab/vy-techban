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
- [ ] `equipment-service` (assets, terminals).
- [ ] `whitelabel-service` (settings versionadas, provider_refs,
      maintenance_windows).
- [ ] `notification-service` (notifications, dispatch via NATS).

## Fase D — Motor financeiro (sandbox)

- [ ] `wallet-service` (accounts, ledger entries — imutável).
- [ ] `charge-service` (payments, captures idempotentes).
- [ ] `debit-service`, `link-service` (+ rotas públicas `/pay/{token}`
      via gateway).
- [ ] `vault-service` (tokenização sandbox — resolve a decisão pendente
      do monólito como fronteira dedicada).
- [ ] `settlement-service` (receivables, runs, reconciliação, antecipação
      simulada, porta de adquirente).
- [ ] `audit-service` (consumer NATS de `*.event.*`, trilha imutável,
      exports).
- [ ] `benefits-service` (points/plans) e `products-service` (seguros,
      capitalização, crédito — adapters determinísticos).

Padrão obrigatório a partir desta fase: **outbox** — mutação + evento na
mesma transação; relay publica no JetStream.

## Fase E — Canais

- [ ] Portar SPA do monólito (ou separar em 3 apps: backoffice, portal,
      superapp — decisão aberta).
- [ ] WebSocket no gateway para notificações em tempo real.

## Fase F — Kubernetes + Chaos Engineering

- [ ] Manifests/Helm em `deploy/k8s/`; k3s ou kind local.
- [ ] Chaos Mesh instalado; experimentos:
  - pod-kill em serviço de domínio → gateway deve degradar, não cair;
  - network delay entre gateway → authn → timeouts/retries/circuit breaker;
  - perda de mensagens NATS → outbox relay deve reenviar;
  - partição Postgres → readiness flipa e tráfego desvia.
- [ ] GameDay documentado em `docs/chaos/` (hipótese, experimento,
      resultado, correção).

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
- Split da SPA em 3 frontends ou SPA única com abas (igual ao monólito).
- Sessões: banco `authn` vs cache Redis (avaliar quando houver carga).
- Contract testing entre serviços (OpenAPI diff ou Pact).
