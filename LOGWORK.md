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

## Fase C restante — equipment, whitelabel, notification

- `equipment-service`: assets + terminals (captures ficaram no
  charge-service — são pagamento, não ativo).
- `whitelabel-service`: settings versionadas, provider_refs,
  maintenance_windows.
- `notification-service`: primeiro consumer NATS do case — novo
  `platform.EnsureConsumer` (durable JetStream consumer), Nack em falha
  transiente de persistência para redelivery; `providerId` extraído do
  payload do evento.

## Fase D — motor financeiro (todos os 9 serviços)

- `wallet-service`: accounts + ledger imutável (saldo derivado de
  entries, débito nunca negativa — `insufficient balance`), scheduled
  payments, rotas `/internal/v1/entries|accounts/{id}/balance` para
  serviços irmãos.
- `charge-service`: payments sandbox (`authorized→captured/cancelled/
  failed`, métodos card/pix/boleto, demais→invalid input), criação com
  idempotencyKey, captures digital/physical com idempotência
  transacional — replay retorna o mesmo capture.
- `debit-service`: recurring_debits, `day_of_month` 1–28 validado no
  domínio (29→invalid input confirmado no E2E).
- `link-service`: payment_links static/recurring, validações
  (amount>0, currency default BRL, expiresAt futuro RFC3339, maxUses>0),
  checkout público `POST /api/v1/pay/{token}` (allowlist no gateway —
  token é a credencial); desconhecido/expirado→404, revoked/esgotado→
  unavailable; cobra via charge-service REST e incrementa uso + grava
  link_charge na mesma transação.
- `vault-service`: tokenização sandbox — só token+metadados (brand,
  last4), nunca PAN; Luhn validado.
- `settlement-service`: receivables `scheduled→settled`, run credita
  wallet via REST interno (E2E: receivable 5000 → run settledCount=1 →
  balance=5000), reconciliação captured×settled, antecipação simulada
  (feeBps→netCents).
- `audit-service`: consumer de todos os streams `*_EVENTS`, trilha
  imutável — E2E: 12+ eventos de 7 streams auditados.
- `benefits-service`: points/plans/offers marketplace, cross-check de
  person via REST interno.
- `products-service`: seguros/capitalização/crédito com adapters
  determinísticos; contracts com cross-check de person (p1→404,
  person real→created→cancelled).

## Fix — migration runner (bug real)

- `platform.RunMigrations` dividia o arquivo em `;` — um `;` dentro de
  comentário SQL no `0002_wallet.sql` concatenava comentário + statement
  seguinte → `syntax error at or near "balance"`. Parser agora trata
  comentários antes de dividir. Como a platform é linkada em todos os
  binários, todas as 18 imagens foram rebuildadas.

## E2E consolidado (Fase E parcial)

- Stack completa validada via gateway-v5 :18084 (compose sandbox):
  person → wallet (overdraft bloqueado) → charge (pix authorized,
  capture idempotente replay=mesmo id) → link público (maxUses esgota)
  → vault (Luhn rejeita) → debit (dia 29 rejeita) → receivable →
  settlement run → saldo creditado → reconciliação → trilha auditada.
- Contratos confirmam decodificação estrita (unknown field→invalid body).
- `make lint` + `make test` verdes; disco cheio resolvido com
  `go clean -cache -modcache` (~1.1G) para rebuild das imagens.

## Fase E — resiliência, realtime e SPA

- `pkg/platform/resilient.go`: `ResilientClient` (timeout 5s, retry
  exponencial+jitter em erros transientes/5xx/429, circuit breaker por
  upstream: 5 falhas→open, cooldown 10s, 1 probe half-open) + métricas
  `vyms_upstream_calls_total{upstream,outcome}` e
  `vyms_upstream_circuit_open{upstream}`. GET/HEAD retentam por
  padrão; outros métodos exigem `DoJSONIdempotent` (contrato idempotente
  explícito) — POST nunca retenta cegamente.
- Idempotência real no ledger: `0003_wallet.sql` cria
  `ledger_entries_payment_uniq` (UNIQUE parcial em
  provider_id+payment_id); `PostEntry` retorna a entry existente em
  replay — settlement credita via `DoJSONIdempotent` sem risco de
  double-credit. E2E: mesmo paymentId → saldo 3000, não 6000.
- Call sites migrados: settlement→wallet (idempotent), settlement→charge,
  link→charge (idempotencyKey), authn→provider, authn→authz,
  benefits/products→person.
- Realtime: `GET /api/v1/realtime` no gateway — WebSocket com JWT via
  `?token=` (browser não seta Authorization no upgrade), eventos NATS
  core `>` fan-out por tenant (providerId do payload), ping 30s, drop
  em cliente lento. Validado: `wallet.account.created` entregue no WS.
- Grafana: dashboard `vyms-overview` provisionado
  (`deploy/grafana/dashboards` + provisioning/dashboards.yaml) — serviços
  up, breakers abertos, chamadas rejeitadas, rate por upstream, goroutines,
  memória. Importado também via API na instância rodando (container não
  recriável no sandbox).
- SPA portada: `web/` copiada do monólito (29 arquivos, contrato de login
  já compatível — campo `provider`). Gateway serve o build via `WEB_DIR`
  (mesma origem → sem CORS, WS no mesmo processo), com fallback de
  index.html para rotas client-side e `/internal/` bloqueado.
  Endpoints ainda sem serviço (backoffice/metrics, catalog, campaigns,
  crm/regional, portal/portfolio, support/tickets, platform/modules,
  notifications/dispatch, marketplace/consents, links) → seções
  renderizam estado vazio; backlog registrado.
- Testes: 6 novos testes de breaker/retry (`resilient_test.go`), vitest
  verde, `make lint` + `make test` verdes.

## SPA — Malha ao vivo (LiveMap)

- Nova seção `LiveMap` + aba "Malha ao vivo": canvas React com os 18
  serviços + NATS + Postgres posicionados por camada.
- Status real: polling `/api/v1/platform/status` a cada 5s (nó vermelho
  quando degraded/down).
- Eventos reais: WS `/api/v1/realtime?token=` — cada evento de domínio
  vira partícula no barramento (origem→NATS→consumers).
- Emulador: botões simulam fluxos (Login, Pagamento PIX, Checkout
  público, Settlement, Evento de domínio) com pacotes animados; clique
  num nó mata/revive (simulado).

## Fix — sessão da SPA derrubada por endpoint ausente

- Bug do código portado: `loadSession` chamava
  `/api/v1/platform/modules` no try principal — o 404 caía no catch e
  fazia `setToken(null)`, devolvendo o usuário à tela de login após
  autenticar. Fetch agora tolerante (try próprio, igual a metrics).
- Implementado `GET /api/v1/platform/modules` no gateway: catálogo dos
  17 serviços como módulos (`implemented` quando /readyz responde,
  `planned` caso contrário), autenticado.

## Script e2e-spa.sh

- Novo `scripts/e2e-spa.sh`: replica a sequência exata de chamadas que a
  SPA faz após login (provisiona tenant+user, login, me, modules) e
  falha se endpoints críticos de sessão quebrarem; endpoints de canal
  ausentes viram WARN. Fecha a lacuna de validação que deixou passar o
  bug de logout por 404 — "a app abre" agora é verificável, não assumido.

## 2026-10-22 — Split da SPA em 3 frontends + fix de acesso

- **Causa raiz do "simulador não abre":** o navegador do usuário roda em
  outra máquina da LAN — `localhost:18087` apontava para o PC dele, não
  para o host dos containers (`192.168.7.15`). URL correta:
  `http://192.168.7.15:18087`. Nenhum bug de aplicação.
- **Split dos frontends (ADR-007):** `web/` virou monorepo leve —
  `web/shared/` (lib, components, sections, styles) + `web/apps/
  {backoffice,portal,superapp}` com entry/config próprios; alias
  `@shared`; build combinado em `dist` (`/` backoffice, `/portal/`,
  `/app/`). Backoffice perdeu as abas Portal/Superapp.
- `SessionGate` extraído para `shared/components` — ciclo de sessão
  (restore, invite, login, logout) compartilhado pelos 3 canais.
- `spaHandler` do gateway: fallback por ancestral mais próximo
  (`/app/x` → `/app/index.html`) em vez de sempre `/index.html`.
- Validado no ar: `/`, `/portal/`, `/app/` e deep link `/app/x` → 200
  em `192.168.7.15:18087`; login + `/me` 200; `npm run build` (tsc +
  3 vite builds), `npm test`, eslint e `go vet` verdes.
- gateway-v11 recriado na :18087 (v9 morreu após stop tardio; v10
  serviu de validação intermediária na :18088).
- Disco voltou a encher durante o recreate — `docker builder prune`
  liberou ~1.8G de build cache.

## 2026-10-22 — Restyle visual "ops console" nos 3 frontends

- Frontend estava com o visual genérico portado do monólito (slate-950 +
  cyan/emerald, cards iguais). Novo design system com identidade fintech:
  - tokens Tailwind v4 em `shared/styles/main.css`: paleta `ink-*`
    (#0B0E14→#2E3750), `fg-*` para texto, acento âmbar `acc-*` (#F0A840),
    status `ok/bad/info/warn`; Inter para UI + JetBrains Mono para
    valores/ids (persona "ledger").
  - `shared/components/AppShell.tsx`: sidebar fixa com grupos de nav,
    ícones lucide-react, topbar com tenant + usuário; usado pelos 3 apps.
  - Login dividido: painel de marca com stream animado de lançamentos do
    ledger (`.ledger-stream`, respeita prefers-reduced-motion) + form.
  - Componentes compartilhados restilizados (StatCard mono, DataTable
    densa, StatusBadge com dot, Field/SearchField, ModuleCard,
    StatusWidget, InviteAccept); todas as 13 sections migradas de
    slate/emerald para a paleta nova (script de replace, 223 linhas).
  - Hexes do canvas do LiveMap harmonizados com a paleta.
- Verificado no navegador real via vy-browser-mcp: sidebar renderizada
  autenticada em `192.168.7.15:18087` (sessão persistida do login
  anterior). Causa do "não mudou": abas antigas com bundle cacheado —
  hash novo + reload resolve; usuário precisa de Ctrl+F5 nas abas velhas.
- `npx tsc -b`, 3 vite builds, vitest 2/2 e eslint verdes; teste do App
  atualizado para o novo chrome (texto do login e e-mail do usuário).
- Skill `anthropics/skills@frontend-design` instalada e usada como
  guia de direção de arte.

## 2026-10-22 (cont.) — Dois bugs de entrega do frontend corrigidos

- **CSS ausente:** Tailwind v4 auto-detecta fontes a partir do root de
  cada app (`apps/*`) — `web/shared/` ficava fora do scan, então os
  utilitários `ink-*/fg-*/acc-*` dos componentes compartilhados não eram
  emitidos (CSS ~5KB). Fix: `@source "../.."` no `main.css` → 26.8KB,
  todos os utilitários presentes. Commit 97f869d.
- **Containers deploy-* com binários velhos:** os serviços do compose
  rodavam skeletons (criados antes das fases C/D; imagem retagueada mas
  container nunca recriado) — daí 404 em `/persons`, `/refs`, `/settings`
  etc. Recriados com `docker rm -f` + `compose up -d --no-deps` (o
  `--no-deps` evita o recreate do postgres, que o daemon não consegue
  matar). Resultado: 17/17 upstreams `ready` e todas as rotas de domínio
  respondendo (persons, proposals, wallet, payments, links, settlement,
  benefits, products/contracts, audit, whitelabel).
- Nota operacional: neste sandbox `docker restart` NÃO pega imagem
  retagueada — precisa rm -f + create.

## 2026-10-22 (cont.) — Superapp e Portal reconstruídos como produtos reais

- As sections portadas chamavam endpoints inexistentes
  (`/api/v1/portal/portfolio`, `/campaigns`) — por isso pareciam
  esboços vazios. Reescritas sobre as APIs reais (2 subagentes):
- **Superapp (~1320 linhas):** hero de saldo com toggle, chips de
  contas (balance via `/accounts/{id}/balance`), ações rápidas
  (Pix/boleto/agendar), extrato com filtros, agenda (scheduled +
  recurring debits 1-28), pontos (earn/redeem), marketplace com
  consentimento LGPD, produtos (quote→contract→cancel). Nav: Início,
  Extrato, Pagar, Agenda, Pontos, Produtos.
- **Portal (~690 linhas):** KPIs (capturado/a receber/liquidado/links),
  recebíveis com simulação de antecipação inline, liquidações (run
  gated por canApprove), links de pagamento (criar/copiar URL pública
  /pay/{token}/revogar), vendas, reconciliação com diferença destacada.
- Divergências de contrato corrigidas pelos agentes ao validar nos
  routers Go: key `scheduledPayments` (o código antigo lia `scheduled`
  — quebrado), `marketplace/consents` exige `granted`, contracts
  filtram por `kind` (não personId), balance não vem embutido em
  WalletAccount.
- Tipos legados de `shared/lib/api.ts` divergem dos payloads reais —
  agentes usaram tipos locais; alinhar api.ts depois (dívida).
- Validado no navegador real: sidebar com 6 telas por canal, dados
  reais (contas do wallet, KPIs). tsc/eslint/vitest verdes.

## 2026-10-22 (cont.) — Malha ao vivo: anel de status + modal de detalhe

- `/api/v1/platform/status` agora mede latência de cada probe /readyz e
  retorna `health: {nome: {status, latencyMs}}` junto ao mapa legado
  `services` (compatibilidade mantida).
- Novo `GET /api/v1/platform/status/{nome}` (JWT): liveness + readiness
  completos do serviço (http, latencyMs, corpo com versão e failed{}).
- LiveMap: anel interno por nó — verde (ready e <300ms), âmbar
  (degraded ou latência >300ms = sobrecarregado/falhando), vermelho
  (down/error/sim-dead), cinza (sem probe: nats/postgres/gateway).
- Latência em ms exibida sob cada nó; legenda de cores no rodapé.
- Clique simples mantém kill simulado (delay 220ms para distinguir do
  duplo clique); duplo clique abre modal com status completo —
  upstream, liveness, readiness, dependências falhando, refresh 5s.
- Validado ao vivo: debit acusou 490ms (anel âmbar real), detail do
  wallet retorna liveness+readiness completos.

## 2026-10-22 (cont.) — Backoffice: Visão geral com métricas reais

- `web/apps/backoffice/src/App.tsx`: removido o fetch de
  `/api/v1/backoffice/metrics` (endpoint sem serviço — sempre 404).
  Os StatCards agora contam registros via `Promise.allSettled` em
  paralelo sobre endpoints reais de lista (`partners`, `persons`,
  `proposals`, `payments`, `assets`, `audit/events?limit=500`).
- Falha individual (404/403 por falta de escopo) deixa só aquele card
  em '—'; loaders definidos em `STAT_LOADERS` (module scope) com
  envelopes conferidos nas sections e nos routers Go.
- Bônus: cards "Recebíveis em aberto" (`/api/v1/receivables`,
  status pending/scheduled/settling/available) e "Links ativos"
  (`/api/v1/payment-links`, `active === true`).
- Tipo `Metrics` de `shared/lib/api.ts` ficou sem consumidor
  (mantido — contrato compartilhado). `npx tsc -b` e
  `npx eslint apps/backoffice/src/App.tsx` limpos.

## 2026-10-22 (cont.) — Backoffice completado sobre APIs reais (4 agentes)

Sweep de endpoints fake nas sections do backoffice; cada correção
verificada contra os routers Go antes de codar:

- **CRM.tsx**: `crm/leads` existia, `crm/regional` não — reconstruída
  como pipeline kanban de propostas (5 status reais do domain:
  draft/submitted/approved/rejected/cancelled), decisões via
  POST /proposals/{id}/decision (commercial:approve), representantes,
  tarifas, parceiros resolvidos por nome.
- **Finance.tsx**: `reports/fees` e `reports/volumes` inexistentes
  substituídos por relatórios derivados — volumes por método/status
  (payments filtrados por período) e "Antecipações e taxas" (taxa
  implícita = requestedCents - netCents, % = feeBps).
- **App.tsx overview**: `backoffice/metrics` 404 → 8 Promise.allSettled
  reais (partners/persons/proposals/payments/assets/audit/receivables/
  links); 10 StatCards incl. Recebíveis em aberto e Links ativos.
- **Commercial.tsx**: `/links` → `/payment-links` (kind static|recurring
  — domain real, não single|multi), copiar URL /pay/{token}, revogar.
- **Auditoria achou mais 4 quebradas**: Partners (PATCH /partners/{id}
  → /status real), Operations (campo `replayed`, não `idempotent`),
  Audit (evento é {stream,seq,subject,payload,receivedAt} — renderizava
  campos inexistentes; reescrito + CSV client-side), Settings
  ({refs} não {items}; meta como string). Users e Directory OK.
- App passa canApprove p/ CRM. tsc/eslint/vitest/build verdes;
  validado no navegador (kanban + overview reais).

## 2026-10-22 (cont.) — White-label de verdade: branding runtime + editor

- A marca cadastrada no whitelabel-service não era aplicada em lugar
  nenhum — virou sistema completo (2 agentes):
- **Runtime** (`shared/lib/brand.ts` + `BrandProvider`): após login,
  GET /settings carrega brand.*/whitelabel.*/locale.* do tenant e
  aplica `applyBrand` — sobrescreve as CSS vars `--color-acc-*` via
  color-mix derivado (400=primary, 300/500=hover claro/escuro,
  950=surface tint), secondary→info-*, document.title="Marca — Canal",
  favicon injetado, resetBrand() no unmount. 403 sem settings:read →
  tema padrão silencioso.
- **AppShell**: logoUrl substitui monograma VY, tenant chip mostra
  brand.name, tagline no rodapé da sidebar.
- **Editor** (`shared/sections/Branding.tsx`, nova aba "Marca &
  Domínio" no backoffice): identidade brand.*+whitelabel.* com color
  pickers, preview ao vivo (mini-app com inline styles do draft),
  localidade, refs kind=brand (criar/toggle), histórico versionado
  (?key= por chave, merge+sort — o endpoint exige key), suporte.
  Salva só campos alterados, por bloco.
- Backoffice App.tsx: BrandProvider envolvendo AppShell + nav item.
- **Validado ao vivo**: POST 4 settings (Aurora Pay, #7c5cff, #3dd68c,
  tagline) → reload → título "Aurora Pay — Backoffice", editor carrega
  valores reais. Salvamento por versão (auditado) no backend.

## 2026-10-22 (cont.) — Central de notificações no chrome compartilhado

- Novo `web/shared/components/NotificationBell.tsx`: sino na topbar com
  badge de não-lidas (createdAt > last-seen em localStorage
  `vy_notif_seen_<tenant>`; sem mark-as-read no backend), dropdown
  w-80 (fecha em X/fora/Esc) com ícone por channel, subject/body
  truncados, tempo relativo pt-BR (Intl.RelativeTimeFormat) e status
  (pending→pendente/warn, sent→enviada/ok). Poll 30s; itens não-lidos
  ficam destacados via baseline capturado na abertura; sino some após 3
  falhas consecutivas (ex.: 403 sem notifications:read).
- `AppShell.tsx`: `<NotificationBell tenant userEmail />` à esquerda do
  email na topbar — cobre os 3 canais de uma vez.
- Contrato real (notification-service): GET /api/v1/notifications →
  {notifications:[{id,providerId,channel,recipient,subject?,body,
  status,sentAt?,createdAt}]} ordenado por created_at DESC; gateway já
  proxia /api/v1/notifications → notification.
- tsc -b, eslint (arquivos tocados) e vitest verdes.

## 2026-10-22 (cont.) — Limpeza e amarração do frontend (web/)

- **`shared/lib/api.ts`**: removidos tipos órfãos sem consumidor
  (Metrics, FeesReport, VolumesReport, FeeLevel, AuthorizedLink,
  ScheduledPayment, AuditEvent legado, PortfolioEntry, Campaign,
  CatalogItem, Ticket, Lead, Capture, RegionalStats, OfferConsent).
  `WalletAccount` corrigido para o contrato real do wallet-service
  ({id, providerId, personId?, partnerId?, kind, currency, createdAt}) —
  `balanceCents` removido: saldo só via GET /accounts/{id}/balance.
- **`sections/Audit.tsx`**: `AuditEvent` local (shape correto:
  id/stream/seq/subject/payload/receivedAt) agora é exportado e usado
  pelo backoffice App.tsx — fonte única do contrato.
- **`sections/Finance.tsx`**: saldos de wallet passam a ser buscados por
  conta em /accounts/{id}/balance (mapa id→cents, falha → '—'), em vez
  de ler balanceCents inexistente do payload da conta.
- **`sections/Branding.tsx`**: TODO resolvido — "Aplicar ao app" chama
  applyBrand(draft→BrandConfig) e o app muda de cor ao vivo; "Reverter"
  restaura a marca persistida do tenant (resetBrand + applyBrand do
  useBrand). Badge "preview ativo" e aviso "rascunho alterado" via
  assinatura JSON do draft; cleanup no unmount reverte se ainda ativo.
- **`components/SessionGate.tsx`**: rota pública /invite/{token} agora
  aceita prefixo de canal (/portal/invite/, /app/invite/) — portal e
  superapp aceitam convites; corrigido loading bg-slate-*/text-slate-*
  para tokens do tema (ink-950/fg-500).
- **`components/InviteAccept.tsx`**: pós-aceite e link "Ir para o login"
  redirecionam para a base do canal atual (/, /portal/, /app/).
- Verificado: todos os endpoints chamados existem no gateway
  (platform/modules é servido pelo proxy do próprio gateway);
  SessionGate envolve portal e superapp; nenhum console.log/`any`.
- tsc -b, eslint --max-warnings=0, vitest e build dos 3 apps verdes.

## 2026-10-22 (cont.) — Revisão completa + modo demo (3 agentes + fixes próprios)

Sweep geral "produção" pedido pelo usuário — pontas soltas fechadas:

- **Checkout público real** (gap encontrado): link copiável não tinha
  página — o token só servia via POST na API. Novo: página de checkout
  embutida no gateway (`GET /pay/{token}` → HTML vanilla dark, fetch
  preview + POST pagamento, zero dependência de build) + `GET
  /api/v1/pay/{token}` preview público no link-service (só campos de
  exibição; token é a credencial — mesmo trust model do POST).
  Botões "copiar link" agora copiam `/pay/{token}` (a página).
- **Bug crítico corrigido**: replay de `idempotencyKey` retornava
  HTTP 500 — `FindByIdempotencyKey` fazia scan de colunas do LEFT JOIN
  captures em `string` não-nulável. Scan em `sql.NullString` → replay
  retorna mesmo id + `replayed:true` (validado ao vivo).
- **Central de notificações** (`NotificationBell`): sino na topbar dos
  3 canais, badge de não-lidas (last-seen em localStorage por tenant),
  dropdown com ícone por canal, tempo relativo pt-BR, poll 30s, some
  após 3 falhas (ex.: sem `notifications:read`).
- **Sweep frontend**: 14 tipos órfãos/errados removidos de api.ts
  (Metrics, FeesReport, VolumesReport, AuditEvent legado, PortfolioEntry,
  Campaign, Ticket, Lead, Capture...); WalletAccount corrigido (sem
  balanceCents); Finance busca saldo por conta real; Branding integra
  applyBrand (preview "Aplicar ao app" retemiza o shell de verdade +
  Reverter); /invite/{token} aceita prefixo /portal/ e /app/;
  InviteAccept redireciona para o canal certo.
- **Modo demo**: `scripts/demo-seed.sh` (404 linhas, idempotente) +
  `make demo` (stack + seed) — tenant `demo` (admin@demo.local /
  Demo1234!) com ~150 registros: marca Aurora Pay, 5 bancos/MCCs/
  bandeiras refs, 8 pessoas, 3 parceiros, 10 propostas em todos os
  status, R$ 50k em créditos, 15 pagamentos, capturas, links usados,
  recebíveis, liquidação, antecipação, débitos, agendamentos, planos,
  marketplace, pontos, contratos, terminais, manutenção, leads.
  Testado ao vivo: 149 criados / 0 falhas; re-run: 103 criados,
  46 skipped (idempotência por runs). `make demo-reset` = novo tenant
  demo-<timestamp>. `make services` permanece limpo.
- e2e-spa.sh: tolerated-gaps atualizado (só 4 gaps legítimos restam).
- Pendência conhecida: `localhost:8110/8101` apontam para a stack
  paralela vyms-* (deploy-* não publica as portas internas) — seed usa
  IPs da rede deploy_default via PROVIDER_URL/AUTHN_URL (documentado
  no header do script).
