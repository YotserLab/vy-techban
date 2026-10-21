# LOGWORK — VY TechBan MS

Registro append-only de trabalho e decisões. Nunca sobrescrever entradas.

## 2026-10-20 — Fundação (Fase A)

- Repositório criado do zero, separado do monólito `../vy-techban`
  (ADR-001). Módulo `github.com/yotserlab/vy-techban-ms`, versão `0.1.0`.
- `docs/ARCHITECTURE.md`: 4 camadas da arquitetura de referência mapeadas
  para 18 serviços (1 por caixa); comunicação REST externa/interna +
  NATS JetStream; um banco Postgres por serviço.
- ADRs 001–006 aprovadas/registradas: repo separado, Compose→k8s,
  JetStream, granularidade fina, hexagonal por serviço, REST interno.
- `pkg/platform`: env config, slog JSON, health/readiness, graceful
  shutdown, pgx, JetStream, OTel tracing, métricas Prometheus, IDs,
  migrations embed, HTTP client com timeout/retry, outbox, JWT.
- `scripts/new-service.sh` gera skeleton hexagonal
  (domain → ports → adapters) com migrations embed.
- `deploy/compose.yaml`: Postgres (init 17 bancos), NATS -js, OTel
  Collector → Jaeger, Prometheus, Grafana, 18 serviços.
- Validação: `go build`/`vet`/`gofmt` verdes; `docker-compose config`
  OK; smoke do api-gateway respondendo healthz/readyz/status.

## 2026-10-21 — Fase B: vertical slice da borda

- Implementados `provider-service` (providers + partners),
  `authz-service` (roles→scopes do monólito, grants, JWT HS256 com
  claims `prv`/`prt`/`sid`/`scp`), `authn-service` (bcrypt, sessões 12h,
  MFA TOTP RFC 6238 ±1 step, invites, bootstrap interno) e `api-gateway`
  (rotas por prefixo, allowlist pública, JWT na borda, bloqueio de
  `/internal/*`, status agregado).
- `authn` resolve slug de provider via REST interno no `provider-service`
  e manda o `authz-service` mintar o token — dependências síncronas
  documentadas (login falha fechado se alguma cair).
- Outbox ativo: mutação + evento na mesma transação
  (`platform.InsertOutbox`), relay com `FOR UPDATE SKIP LOCKED` publica
  no JetStream. Adicionado `platform.EnsureStream` (streams
  `<PREFIX>_EVENTS`, subjects `<prefix>.>`); sem isso o publish falhava
  com "no response from stream".
- Fix OTel: `resource.NewSchemaless` no merge de resource — o SDK
  v1.47 traz semconv 1.43 e conflitava com o semconv 1.26 do platform.
- Scaffolding regenerado no padrão corrigido (domínio dono das portas
  driven, migrations embed, EnsureStream).
- Testes: vetores oficiais RFC 6238 (TOTP), JWT round-trip/expiração/
  assinatura, roles→scopes, rotas e allowlist do gateway, Login do authn
  com fakes (senha errada, slug desconhecido, usuário bloqueado, MFA).
  `make lint` e `make test` verdes.
- E2E validado com Postgres 17 + NATS -js em containers (`--cap-drop
  ALL` + caps mínimas — sandbox não aceita caps padrão) e binários
  nativos: criar provider → bootstrap user → login no gateway → JWT →
  `/me`, `POST /partners`, status agregado; negativos 401/404 OK;
  eventos `provider.provider.created` e `provider.partner.created`
  publicados no JetStream.
- `scripts/e2e-smoke.sh` criado e passando (SMOKE PASS) contra o
  ambiente de validação.
- Slice containerizado: imagens `vyms/*:0.1.0` (binário estático +
  `FROM scratch`, ~23MB) — buildkit não roda RUN neste daemon.
- `deploy/compose.sandbox.yaml` (override) + `scripts/build-images.sh`:
  `cap_drop ALL` em tudo, caps mínimas no Postgres, `!override` nas
  portas conflitantes. Stack inteira sobe:
  `docker-compose -f deploy/compose.yaml -f deploy/compose.sandbox.yaml up -d`.
- Fixes reais do compose: tag jaeger `1.62`→`1.62.0` (manifest
  inexistente); nats ganhou `-m 8222` (healthcheck batia no monitoring
  desligado); healthcheck do Postgres apontava para o db `techban`
  inexistente → `-d postgres`.
- Observabilidade E2E confirmada: Jaeger registra trace distribuído do
  login (api-gateway → authn → provider, 5 spans); Prometheus e Grafana
  (datasource provisionada) respondendo. Fase B concluída com compose.

## person-service — primeiro domínio real (Fase C, parcial)

- Regras portadas do monólito (`store.go`/`domains.go`): persons PF/PJ
  com `UNIQUE(provider_id, document)`; `partner_id` opcional;
  `person_relationships` bidirecional, sem auto-relacionamento e ambos
  os lados obrigatoriamente do mesmo tenant.
- Domínio puro + porta driven `Store` + adapter postgres com outbox:
  eventos `person.person.created` e `person.relationship.created`
  publicados no JetStream (stream `PERSON_EVENTS`).
- HTTP: `GET/POST /api/v1/persons`, `GET /api/v1/persons/{id}`,
  `GET /api/v1/persons/{id}/relationships`,
  `POST /api/v1/persons/relationships`, `GET /internal/v1/persons/{id}`
  (lookup para serviços irmãos) — escopos `directory:read/write`,
  tenant extraído do JWT (`ClaimsFrom`), nunca de headers forjáveis.
- Gateway: upstream `person` (`PERSON_URL`) e prefixo `/api/v1/persons`.
- Bug de ambiente: o banco `person` já tinha `0001_init.sql` aplicada
  (skeleton antigo, só outbox) — nova migration teve que ir para
  `0002_persons.sql` (regra: nunca editar migration já aplicada).
- Recreate de containers impossível no sandbox (daemon não mata
  containers): validação feita com `person-v2`/`gateway-v2` criados
  manualmente na `deploy_default` com `--cap-drop ALL`.
- E2E via gateway: create PF/PJ, list, search `?q=`, get, dup doc→409,
  kind inválido→400, relationship + leitura bidirecional, self→400,
  related inexistente→404, sem token→401; outbox publicada (3 eventos).
- Testes de domínio com fakeStore: validações, conflito tenant+documento,
  guarda de relacionamento (self/kind/missing/cross-tenant), leitura
  bidirecional. `make lint` e `make test` verdes.

## commercial-service (Fase C)

- Regras portadas: representatives `UNIQUE(provider_id,code)`;
  proposals nascem `submitted` e decisão (approved/rejected/cancelled)
  validada contra mapa de transições — implementada como UPDATE
  condicional atômico (`status = ANY(allowedFrom)`), regra no domínio
  e atomicidade no adapter; tariffs versionados multinível
  `UNIQUE(provider_id,name,level,version)`, version<=0 → 1, bps 0-10000;
  crm_leads com stages fixos (prospect→won/lost, sem ordem rígida).
- Decisão de fronteira: offers/marketplace (escopo `catalog:*`) ficou
  fora — pertence a benefits/products, não a commercial.
- Rotas: `/api/v1/representatives|proposals|tariffs|crm/leads` com
  `commercial:read|write|approve`; gateway upstream `commercial`.
- Mesma armadilha de migration: `0002_commercial.sql` (0001 do skeleton
  já estava aplicada no banco `commercial`).
- E2E via gateway-v3: rep dup→409, proposal approve→200 + segunda
  decisão→409, tariff dup→409 + bps>100%→400, lead→won + stage ruim→400,
  sem token→401; 6 eventos `commercial.*` publicados no JetStream.
- Testes: fluxo de decisão, guards de transição/tenant, validações de
  tariff e funil de leads com fakeStore.
