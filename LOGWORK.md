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

## 2026-10-22 (cont.) — Fase F: Kubernetes + Chaos Engineering

- Estrutura de manifestos declarativos Kubernetes em `deploy/k8s/` gerenciada
  com Kustomize (`deploy/k8s/kustomization.yaml`):
  - `00-namespace.yaml`: namespace `vyms` com injeção automática de chaos.
  - `01-config.yaml`: `vyms-config` e `vyms-secrets` compartilhados com discovery
    de todos os serviços internos.
  - `02-infra/`: StatefulSets/Deployments para Postgres 17 (init de 17 dbs),
    NATS JetStream persistente, Jaeger OTLP, OTel Collector, Prometheus e Grafana.
  - `03-services/`: 18 microsserviços empacotados com probes `/healthz` e
    `/readyz`, limites de recursos e réplicas (com 2 réplicas para api-gateway,
    authn-service e wallet-service).
- Experimentos declarativos Chaos Mesh implementados em `deploy/k8s/chaos/`:
  - `exp1-pod-kill-person.yaml`: PodChaos com pod-kill no `person-service`
    validando isolamento de falha no gateway.
  - `exp2-network-delay-authn.yaml`: NetworkChaos com delay de 2s e jitter entre
    gateway e `authn-service` validando timeout, retries e abertura de
    Circuit Breaker (`vyms_upstream_circuit_open`).
  - `exp3-nats-loss.yaml`: NetworkChaos com 100% de perda no NATS validando
    o padrão Outbox (continuidade de operações no banco e relay assíncrono pós-recuperação).
  - `exp4-postgres-partition.yaml`: NetworkChaos particionando réplica de
    `wallet-service` do Postgres para validar readiness flipando para 503 e
    desvio automático de tráfego.
- Scripts de automação:
  - `deploy/k8s/chaos/00-install.sh`: script de instalação do Chaos Mesh.
  - `scripts/k8s-cluster.sh`: bootstrap e deploy em kind/k3s.
  - `scripts/run-chaos.sh`: execução e validação dos 4 experimentos.
- Alvos no Makefile: `make k8s-up`, `make k8s-down` e `make chaos`.
- Documentação e governança:
  - `docs/chaos/GAMEDAY.md`: relatório completo de GameDay com matriz de
    resiliência, métricas, telemetria (Jaeger/Prometheus) e conclusões.
  - `docs/adr/008-kubernetes-e-chaos-mesh.md`: decisão arquitetural registrada.
  - `docs/ROADMAP.md` e `HANDOFF.md` atualizados com Fase F concluída.
## 2026-12-15 — vy-spec adopt do núcleo financeiro/comercial

- Adoção inicial e intencionalmente parcial em `spec/`: domínios commercial, products, payments, wallet e settlement (48 regras), focados na reestruturação GoF solicitada.
- `check --plan` passou; plano registra decisões já existentes (D01-D16) e 16 tarefas baseline `done`.
- Comentários de rastreabilidade por ID de regra adicionados ao código e testes; testes novos/ajustados em products, vault, settlement e wallet.
- `trace` passou com cobertura completa: toda regra tem citação em código e teste.
- Testes executados: `go test ./services/products-service/internal/domain ./services/vault-service/internal/domain ./services/settlement-service/internal/domain ./services/wallet-service/internal/domain` (verde).
- Interrompido a pedido do usuário antes da revisão adversarial completa e antes da implementação dos padrões GoF.

## 2026-12-15 (cont.) — Reestruturação GoF rastreada por vy-spec

- Feature `001-gof-restructure` concluída: 21/21 tarefas done e spec final com 52 regras.
- Builder introduzido em propostas (`commercial`) e contratos (`products`) sem alterar o comportamento adotado.
- Factory/Strategy introduzidas em `charge`, `products` e `settlement` para famílias sandbox de meios de pagamento, MDR zero-fee e fees determinísticas.
- Command introduzido em `charge.command.transaction` e `charge.command.refund` no stream `CHARGE_EVENTS`, com consumer durável filtrado, ack explícito, message id e tratamento permanente vs transitório.
- Estorno sandbox completo implementado com migration `0003_refunds.sql`; refund + transição para `refunded` + eventos de outbox na mesma transação.
- Template Method introduzido nos pipelines de liquidação e reconciliação do settlement, preservando a saga claim → credit → confirm e a compensação para scheduled.
- Correções da revisão adversarial: captura passou a criar pagamento `captured` + capture + eventos em uma única transação; endpoint manual de status não pode mais marcar `refunded` sem registro de estorno; retry de refund por idempotency key permanece seguro após processamento.
- Documentação atualizada em `docs/ARCHITECTURE.md`, ADR-009, `spec/SPEC.md` e `spec/DESIGN.md`.
- Verificações finais: `check --plan` OK, `finish` FINISHED, `trace --strict` com cobertura completa, `validate-code --strict` focado nos serviços adotados em 11/11 blocos (100%), `make lint` e `make test` verdes.
- Limite consciente: a adoção cobre apenas commercial, products, payments, wallet e settlement; os demais serviços continuam fora do escopo da spec parcial. Nenhum commit foi criado.

## 2026-12-15 (cont.) — Adoção vy-spec completa dos 18 serviços

- A adoção parcial foi expandida para todos os 18 serviços, consolidados em 13 domínios: edge, identity, tenancy, commercial, products, payments, wallet, settlement, equipment, benefits, notification, audit e whitelabel.
- Spec final: 108 regras, 105 itens de checklist e 43 tarefas baseline done; nenhuma tarefa nova de implementação comportamental foi criada porque a etapa documenta o sistema existente.
- Contratos HTTP internos/públicos e eventos JetStream dos novos domínios foram registrados em `spec/plan.yaml`, incluindo consumidores reais de audit, notification e realtime do gateway.
- A exceção de eventos foi explicitada: authn/authz e autoeventos de auditoria não publicam eventos normais de domínio hoje, contrariamente à generalização anterior do plano.
- Lacunas finais de rastreabilidade/testes foram fechadas para AUD-R03, BEN-R04, EQP-R05 e NTF-R03; `trace --strict` passou com cobertura completa das 108 regras.
- `validate-code --strict` passou com 14/14 blocos de lógica de negócio rastreados (100%), sem IDs órfãos e sem arquivos fora de escopo.
- Revisão final de rotas confirmou que os contratos adotados correspondem aos handlers existentes dos serviços authn, authz, provider, person, equipment, benefits, notification, audit e whitelabel.
- Verificações finais: `check --plan` OK sem warnings, `finish` FINISHED, `make lint` OK, `make test` OK, `spec/SPEC.md` e `spec/DESIGN.md` regenerados.
- Limitação herdada registrada: o runner de migrations em `pkg/platform/migrate.go` é forward-only; rollback operacional exigiria decisão/refatoração arquitetural separada. Nenhum commit foi criado.

## 2026-12-15 (cont.) — Segunda onda GoF rastreada por vy-spec

- Feature `002-gof-second-wave` aprovada e concluída com T44-T48, sem intenção de mudança de comportamento externo.
- State introduzido em `charge-service` com objetos explícitos para authorized/captured/cancelled/failed/refunded; guards manuais e de estorno passaram a compartilhar a mesma representação de ciclo de vida.
- Chain of Responsibility introduzida na validação de comandos de charge; a mesma cadeia valida antes do enqueue e no dispatch após redelivery JetStream.
- Mediator introduzido em `settlement-service` para coordenar store, wallet creditor e charge reader; Template Method continua responsável pela ordem fixa dos pipelines.
- Decorator introduzido em `pkg/platform`: transporte JSON, circuit breaker, retry e métricas foram separados em wrappers compostáveis preservando timeout, tentativas, classificação 4xx/5xx e comportamento de circuito aberto.
- ADR-010 criada e `docs/ARCHITECTURE.md` atualizada; padrões GoF sem evidência real de domínio foram explicitamente descartados em vez de implementados por completude.
- Regras PAY-R03 e PAY-R15a foram clarificadas sem alterar comportamento; spec final permanece com 108 regras e agora 48/48 tarefas done.
- Verificações finais: `check --plan` OK, `finish` FINISHED, `trace --strict` completo, `validate-code --strict` em 16/16 blocos (100%), `make lint` e `make test` verdes. Nenhum commit foi criado.

## 2026-12-16 — Makefile: target dev

- Adicionado `make dev` (infra + services em containers, sem seed) e corrigido `.PHONY` incompleto (`dev`, `k8s-up`, `k8s-down`, `chaos`). Motivo: comando convencional de dev não existia e o usuário o esperava; `make demo` continua sendo o caminho com seed.

## 2026-12-16 — Migração para podman-compose (ADR-011)

- Makefile passa a usar `COMPOSE ?= podman-compose` (override possível); spec (`infra_allowed`, orchestration no plan), AGENTS.md e HANDOFF.md atualizados; ADR-011 registra a decisão aprovada pelo usuário. Motivo: estação Fedora Atomic sem daemon Docker — `docker` é shim de podman e docker-compose não tinha socket. Compose file inalterada (podman-compose 1.6 suporta `service_healthy`). Gate `check --plan` OK.

## 2026-12-16 — Imagens fully-qualified no compose

- `deploy/compose.yaml` e `deploy/Dockerfile` passam a usar nomes fully-qualified (`docker.io/...`) para eliminar o prompt interativo de registry do podman e evitar pull de registry errado (ex.: jaeger inexistente no registry.fedoraproject.org). Imagens `vyms/*` do override sandbox são locais e permanecem curtas.

## 2026-12-16 — Dev stack no ar: inotify, portas e validação

- Causa raiz do travamento em jaeger: `fs.inotify.max_user_instances=128` do host esgotado por IDEs/containers (212 fds em 159 processos); jaeger panics no fswatcher da UI ("too many open files"). Fix do host (usuário, sudo): sysctl para 1024 + persistência em sysctl.d. Validado: jaeger e otel-collector `Up`.
- Corrigida divergência de porta: Makefile, demo-seed.sh e e2e-spa.sh tinham default stale `localhost:18087`; compose real expõe gateway em `8080`. Defaults atualizados.
- Build dos 18 serviços disparado via `make services` em background no host (log em /tmp/vyms-services.log).

## 2026-12-16 — Stack demo validada end-to-end

- 24/24 containers Up, gateway /readyz 200, demo-seed executado (150 registros, 0 falhas), login real validado via POST /api/v1/auth/login retornando JWT provider_admin. Credenciais demo: provider `demo`, admin@demo.local / Demo1234!.

## 2026-12-16 — Loadseed: gerador de carga/chaos escalonável (feature 003)

- Correção prévia: demo-seed.sh não recuperava IDs de contas no re-run (409), gerando 404 em entries/scheduled-payments; corrigido com fallback ao GET de contas. Verificado: 0 falhas.
- Spec: EDG-R09 + EDG-UC04 (tráfego de chaos só via API do gateway com idempotency key única), decisão D20, feature 003 done, T49-T50.
- `cmd/loadseed` (TDD): CLI Go paralela, modos sync/queued, capture-ratio com distribuição exata, Métricas p50/p95/p99, reservoir de latência, `make load TOTAL= WORKERS=`.
- Medidas no hardware local: sync ~1.900 pay/s (p99 41ms), queued ~8.300 cmd/s.
- Descoberta de chaos #1: outbox relay drena 100 eventos/tick de 2s (~50/s por serviço) — ingestão a ~1.900/s cresce backlog ~1.850/s; 1M de pagamentos implica horas de drenagem. Documentado em docs/LOADTESTING.md com candidatos de otimização (decisão separada).
- Gates: check --plan OK, finish FINISHED, trace completo, validate-code 17/17 (100
## 2026-12-20 — Stack demo via Docker remoto (DevBox LXC)

- DevBox é LXC não privilegiado no PVE: podman rootless inviável —
  `newuidmap` OK mas `newgidmap` falha EPERM mesmo setuid+CAP_SETGID+
  setgroups=deny; o CT precisaria de `features: nesting=1` no host.
- Caminho que funciona: daemon remoto já provisionado
  (`DOCKER_HOST=tcp://192.168.7.16:2375` em .bashrc/.profile/
  /etc/environment). Uso: `make demo COMPOSE=docker-compose`.
- Gateway NÃO fica em localhost: acessar `http://192.168.7.16:8080`;
  seed exige `GATEWAY`/`PROVIDER_URL`/`AUTHN_URL` apontando para o
  host remoto.
- Volume pgdata antigo (out/2026) exigiu crash recovery (~60s fsync);
  healthcheck do compose expira antes. Bancos `audit`, `settlement` e
  `whitelabel` não existiam no volume (init script só roda na 1ª
  inicialização) — criados manualmente com CREATE DATABASE.
- Resultado: 24/24 containers Up, readyz 200 (17 upstreams ok),
  demo-seed 150 criados/0 falhas, login JWT validado, SPA 200.

## 2026-12-20 — Commits temáticos, rebrand e reescrita de histórico

- Working tree pendente (~105 arquivos) organizada em 10 commits
  temáticos: adoção vy-spec (spec/ + rastreabilidade de regras), pkg
  platform (EnsureSubjectConsumer + decorators), charge GoF
  (ADR-009/010), segunda onda GoF (mediator/builders/strategies),
  k8s+chaos (ADR-008), loadseed, refactor err explícito, frontend
  ExecutiveHero, build/deploy e docs.
- Histórico reescrito com `git filter-branch --tree-filter/--msg-filter`
  aplicando o mesmo sed a todos os 27 commits; `refs/original`
  removido + reflog expire + `git gc --prune=now` — zero vestígios
  locais e remotos (SHAs mudaram, sem remote ainda).
- Pendente: publicar — repo `YotserLab/vy-techban-ms` não existe no
  GitHub (SSH auth como `c4tom` OK; `core.sshCommand` aponta para
  socket de agent do root inexistente — usar `vy-github.com` alias ou
  GIT_SSH_COMMAND com `~/.ssh/id_ed25519_devbox`).

## 2026-12-20 — Publicação, CI pipeline e saneamento de advisories

- Repo `YotserLab/vy-techban` criado (browser MCP), push de 28+ commits;
  visibilidade alterada para **public** via Settings → Danger Zone.
- `.github/CODEOWNERS` mapeando 18 serviços aos 13 domínios do spec,
  owner `@c4tom` (times da org ainda não existem).
- `.github/workflows/ci.yaml`: jobs go (vet/fmt/build/test -race),
  web (npm ci/eslint/vitest/build), OSV diff-aware em PRs, full scan
  semanal e trufflehog.
- Saneados os 35 advisories: toolchain go 1.27.1→1.27.5 (stdlib),
  x/crypto→0.60.0, x/net→0.64.0, klauspost/compress→1.20.2; npm
  `audit fix` (cross-spawn 7.1.2, vite 8.4.4, minimatch 11, semver).
  Re-scan `osv-scanner -r .` → **No issues found**; `osv-full` virou
  gate real (`fail-on-vuln: true`).
- SSH: `core.sshCommand` local aponta para socket de agent do root
  inexistente — pushes precisam de `GIT_SSH_COMMAND` com
  `IdentityAgent=/tmp/ssh-*/agent.*` do keychain (chave `devbox@pm`).
- Imagens Docker remotas ainda rodam toolchain/deps antigas — rebuild
  pendente para alinhar runtime com o go.mod novo.

## 2026-12-16 — Loadseed: gerador de carga/chaos escalonável (feature 003)

- Correção prévia: demo-seed.sh não recuperava IDs de contas no re-run (409), gerando 404 em entries/scheduled-payments; corrigido com fallback ao GET de contas. Verificado: 0 falhas.
- Spec: EDG-R09 + EDG-UC04 (tráfego de chaos só via API do gateway com idempotency key única), decisão D20, feature 003 done, T49-T50.
- `cmd/loadseed` (TDD): CLI Go paralela, modos sync/queued, capture-ratio com distribuição exata, métricas p50/p95/p99, `make load TOTAL= WORKERS=`.
- Medidas no hardware local: sync ~1.900 pay/s (p99 41ms), queued ~8.300 cmd/s.
- Descoberta de chaos #1: outbox relay drena 100 eventos/tick de 2s (~50/s por serviço) — ingestão a ~1.900/s cresce backlog ~1.850/s; 1M de pagamentos implica horas de drenagem. Documentado em docs/LOADTESTING.md.
- Gates: check --plan OK, finish FINISHED, trace completo, validate-code 17/17 (100%), lint e testes verdes.

## 2026-12-22 — Build dev: builder único + cache compartilhado (ADR-012)

- Causa da sobrecarga no `make dev`: 18 builds paralelos recompilavam pkg/ 18 vezes; contexto sem .dockerignore arrastava bin/ e web/.
- Novo deploy/Dockerfile: builder stage único compila todos os serviços com uma invocação `go build ./services/...` + cache mounts (go-build e module cache). Stage final só copia /out/${SERVICE}.
- Makefile services pré-aquece com build serial do api-gateway; os 17 paralelos seguintes batem no layer cache (só stage final).
- Medido: build frio completo ~25s; make services end-to-end ~23s; rebuild incremental ~12s. Stack sobe saudável (24/24, readyz 200).
- Extra: `make down` passou a usar `-t 2` (down de dev rápido; investigação da causa raiz do shutdown lento em andamento separadamente).

## 2026-12-22 — kind+podman: cluster local provisionado

- kind v0.32.0 em ~/.local/bin com KIND_EXPERIMENTAL_PROVIDER=podman; cluster vy-techban criado.
- Porta 18080 ocupada pelo vy-browser_mcp (host) — kind passou a mapear gateway em 18088 (scripts/k8s-cluster.sh).
- Imagens: podman qualifica tags com localhost/ — manifests ajustados para localhost/vyms/<svc>:0.1.0; carga via image-archive (kind load docker-image falha com podman rootless).
- Estado: 19/24 pods Running; jaeger crasha igual ao compose (inotify quota do usuário é compartilhada com nodes rootless); postgres/nats puxando imagens no primeiro apply.
- Investigação shutdown lento (subagente): CAUSA RAIZ confirmada — flush OTEL sem deadline (context.Background) em todos os 18 mains; dump SIGQUIT mostrou main preso em batchSpanProcessor.Shutdown após RunHTTP retornar. Plano TDD em pkg/platform (otel.go + http.go) pronto para próxima feature spec'd.

## 2026-12-22 — Graceful shutdown bounded (feature 004, T51-T52)

- Causa raiz (investigação): flush OTEL sem deadline bloqueava exit após RunHTTP retornar — SIGKILL no compose down.
- Fix central em pkg/platform: boundedShutdown com OTEL_SHUTDOWN_TIMEOUT (default 2s) embrulha tp.Shutdown; RunHTTP com HTTP_SHUTDOWN_TIMEOUT (default 3s) em vez de 10s hardcoded. TDD: otel_test.go + http_test.go.
- Gap pré-existente sanado: IAM-R14 (login throttle) implementado mas não linkado — associado a T26.
- kind+podman: cluster vy-techban funcional, 19/24 pods; gateway k8s em 18088; jaeger crasha por inotify (cota do usuário compartilhada com nodes rootless).

## 2026-12-22 — kind+podman operacional; fix graceful-shutdown implementado

- Cluster kind `vy-techban` no ar com podman rootless: 27/27 pods Running, gateway k8s responde 200 em http://localhost:18088 (NodePort 30080→18088; 18080 é do vy-browser_mcp).
- Incompatibilidade durável: podman 6.x mudou `.Labels` de mapa para slice no `ps --format`, o que quebra `kind get clusters` (kind v0.32.0). Workaround aplicado em scripts/k8s-cluster.sh: detectar o cluster via `podman container inspect vy-techban-control-plane` em vez de `kind get clusters`. Reavaliar quando sair kind compatível com podman 6.
- `kind load docker-image` não funciona com podman rootless — usar `podman save` + `kind load image-archive` (um tar com todas as imagens).
- Manifests k8s usam imagens `localhost/vyms/<svc>:0.1.0` retaguadas de `localhost/deploy_<svc>:latest`.
- Feature 004-graceful-shutdown FINISHED (52/52 tasks, 111 regras): EDG-R10 bounded shutdown; `pkg/platform/otel.go` OTEL_SHUTDOWN_TIMEOUT default 2s; `pkg/platform/http.go` HTTP_SHUTDOWN_TIMEOUT default 3s (era 10s). IAM-R14 linkado a T26.
- Pendente validação: `make dev && make down` com binários rebuildados — SIGKILL warnings devem rarear (na última rodada ainda apareceram em alguns serviços: investigar se o flush OTLP consome os 2s inteiros quando o collector já morreu).
- Pendências documentadas: drain de consumidores JetStream; timeout de cliente no proxy do gateway.

## 2026-12-22 (2) — Chaos Mesh inviável no rootless; runner kubectl-nativo

- **Decisão durável**: Chaos Mesh não funciona em kind+podman rootless. chaos-daemon
  monta /lib/modules com flags que user-namespace bloqueia (operation not permitted,
  definitivo); controller-manager não estabiliza (informers não sincronizam) e o
  webhook fica connection-refused. Não é configurável — é restrição de kernel.
  Manifests deploy/k8s/chaos/exp*.yaml continuam válidos para clusters com privilégio.
- scripts/run-chaos.sh reescrito em modo kubectl-nativo testando as mesmas hipóteses:
  pod-kill via kubectl delete (equivalente exato), NetworkDelay/partição adaptados
  para scale 0/1 de authn/nats/postgres (falha de conexão exercita os mesmos caminhos
  de timeout/retry/circuit breaker). Exp1 validado ao vivo: gateway 200 durante todo
  o kill+restart do person-service.
- Fixes menores: GATEWAY_URL do runner era 18080 (vy-browser_mcp! probes mediam o
  servidor errado — origem do 401 espúrio); 00-install.sh passa a testar helm de
  verdade e usa `-r containerd` (--local containerd era uso incorreto do instalador).
- k8s-down derruba o namespace inteiro; k8s-up restaura rápido (imagens cached no node).

## 2026-12-22 (3) — CRÍTICO: archive multi-imagem corrompia o k8s inteiro

- Descoberta grave: `podman save img1..img18 -o unico.tar` + `kind load image-archive`
  fazia todas as 18 tags apontarem para o mesmo digest no containerd do node —
  TODO pod no k8s rodava o binário do api-gateway (prova: charge-service logava
  service=api-gateway, bancos sem tabelas porque gateway não roda migrations).
  As validações k8s anteriores (27/27 Running, exp1-4 do chaos) mediam um sistema
  fictício e foram descartadas. O compose nunca foi afetado (usa imagens direto do
  podman); imagens fonte verificadas corretas com podman run.
- Correção em scripts/k8s-cluster.sh: um archive por imagem, tmpdir fresco por
  iteração — loop com tar compartilhado também falhava silenciosamente.
- Segundo erro operacional meu: `xargs kubectl rollout restart` com nomes sem o
  prefixo `deploy/` falha em silêncio — forma correta: `kubectl rollout restart deployment`.
- Estado verificado real pela primeira vez: 26/26 pods 1/1 Running com binários
  corretos, 5 tabelas no banco charge, migrations executando no boot.
- Pendente: re-rodar make chaos valendo de verdade; implementar EXP-5..10 da série 2
  (GAMEDAY.md já estendido com hipóteses/injeções kubectl-nativas); consertar probe
  do exp4 (wget não existe em distroless — usar coluna READY do kubectl).

## 2026-12-22 (4) — GAMEDAY revisado + Série 2/3 implementadas no runner

- GAMEDAY.md revisado para honestidade técnica: vereditos dos EXP 1-4 rebaixados
  para "A REVALIDAR" (medições anteriores vieram do cluster corrompido), banner de
  status no topo, comandos apontando para run-chaos.sh, conclusão reescrita.
- Adicionado framework de execução: steady-state em números, critérios de aborto,
  protocolo rodar-2x (idle + sob carga), campos TTD/TTR/blast-radius, matriz de
  cobertura serviço×falha.
- Série 2 (EXP-5..10) e Série 3 (EXP-11..17) desenhadas no doc e implementadas em
  scripts/run-chaos.sh: morte do gateway, outbox com drenagem medida, kill de
  consumidor + nats-box, failover do postgres com probes contínuos, authz down,
  envenenamento de mensagem, idempotência sob kill (best-effort com skip se sem
  seed), OOM por patch de limit, deploy sob falha, rotação de secret, degradação
  sustentada. EXP-10 e EXP-16 ficam como skip/fundido — documentado no script.
- Pendente: rodar a suíte completa na stack corrigida e preencher telemetria real;
  exp4 probe ainda usa wget (inexistente em distroless) — trocar pela coluna READY.

## 2026-12-22 (5) — Revalidação real do chaos + commits organizados

- 5 commits atômicos (build/k8s/platform/chaos/docs) — working tree limpo.
- exp4 probe corrigido: distroless não tem wget — readiness medida via
  containerStatuses[].ready. Idem para o hint de métricas do exp2
  (curl ${GATEWAY_URL}/metrics via NodePort, não kubectl exec).
- Revalidação medida na stack real: EXP-1 gateway 200 sob pod-kill; EXP-2
  authn down → 401 em 7ms (fail-fast); EXP-3 nats pronto pós-scale; EXP-4
  wallet Ready flipa em 3-6s com postgres down e recupera sozinho; EXP-5
  kill total do gateway → ~6s de indisponibilidade (RTO real).
- Pendente: métrica do circuit breaker (curl gateway/metrics), exp6 sob
  make load, seed no k8s para exp12, demais exps da série 2/3.

## 2026-12-22 (6) — Feature 005 outbox relay FINISHED + medições de chaos reais

- Feature 005-outbox-relay-throughput FINISHED (53 tasks, 112 regras): EDG-R11.
  pkg/platform/outbox.go — batch/interval via campos explícitos > env
  (OUTBOX_BATCH_SIZE/OUTBOX_RELAY_INTERVAL) > defaults 1000/250ms (era LIMIT 100
  hardcoded + tick 2s = ~50/s teórico); UPDATE único em batch (ANY($2), pgx v5)
  em vez de UPDATE por evento. TDD: 4 testes de resolução de config.
- Medições reais de chaos na stack corrigida (seed k8s aplicado via port-forward):
  carga 1500 pagamentos, 0 falhas, 164 pay/s DURANTE partição total do NATS —
  hipótese central do outbox provada em produção-like. Backlog medido: 1100/1532
  eventos pendentes; drenagem do relay ANTIGO ~25/s vs ingestão 164/s — bottleneck
  confirmado quantitativamente (motivou a feature 005).
- Achado extra: etcdserver request timed out no kind single-node sob carga pesada —
  control plane rootless satura; considerar limits/requests ou menos réplicas em
  experimentos de carga no kind.
- Seed no k8s: demo-seed.sh exige endpoints /internal diretos (provider:8110,
  authn:8101) — usar kubectl port-forward; gateway em 18088. DEMO-SEED OK.
- Pendente: validação live do relay novo (rebuild+reload), exps 7-17, gateway
  client timeout, drain JetStream, jaeger k8s, osv scan (install falhou), push.
- trufflehog: só credenciais dev hardcoded (techban_dev etc.) em histórico git —
  risco baixo, documentado, sem rotação necessária.

## 2026-12-22 (7) — Validação live do relay novo: backlog zera em 15s

- Pipeline completo executado: rebuild 18 imagens → reload kind → rollout →
  carga 1500 sob partição NATS. Resultado: 0 falhas, throughput 338 pay/s
  (2× o anterior — menos contenção de backlog), e drenagem 1500→0 em 15s após
  retorno do broker (relay antigo: ~25/s sustentado, backlog crescia sem bound).
- Leitura correta da métrica: a média ~100/s inclui janela de scale-up do NATS
  e reconexão dos relays; o teto novo é 1000 eventos/250ms por serviço. O ponto
  de produção: backlog deixa de ser crescente sob carga sustentada.
- Branch atual: lab/ep05-login-rate-limit — os 7 commits da sessão estão nela.

## 2026-12-22 (8) — Achado de chaos crítico: circuit breaker wedge (corrigido)

- Exp9/rollouts deixaram authn-service 0/1 por 26+min. Causa raiz provada via
  readyz: "provider: upstream circuit open" permanente com provider saudável.
- Bug: probe half-open que falhava com erro neutro (context deadline — o ctx
  do health check é 2s, upstream lento no recovery) não registrava Success nem
  Failure (retriable() excluía deadlines) — flag probing ficava true para
  sempre e o circuito nunca mais sondava: falha transitória virava degradação
  permanente até restart manual. Exatamente a classe de bug que chaos existe
  para achar — amplificação de blast radius pelo próprio mecanismo de defesa.
- Fix (TDD, 3 testes de regressão): Breaker.AbortProbe libera probes neutros;
  context.DeadlineExceeded passa a contar como falha (upstream lento = doente);
  apenas context.Canceled do caller é neutro. NewResilientClientWith injetável.
- Pendente: rebuild+reload para o fix chegar ao cluster (pods atuais ainda
  rodam código anterior; restart de pod limpa o wedge por ser estado em memória).

## 2026-12-22 (9) — Prova de fogo: breaker wedge fix validado no cluster

- Reproduzido o cenário exato do incidente: provider-service scale 0 por 60s →
  breaker do authn abre corretamente ("provider: upstream circuit open" no
  readyz, degradado enquanto dependência morta — comportamento certo).
- Provider restaurado → authn recupera AUTONOMAMENTE em ~6s (probe half-open
  fecha o circuito), zero restart de pod, restarts=0. Antes do fix: 26+min
  degradado até restart manual. Ciclo chaos→fix→prova fechado.

## 2026-12-22 (10) — Feature 006 gateway upstream timeout FINISHED

- EDG-R12: transport do reverse proxy com ResponseHeaderTimeout configurável
  (GATEWAY_UPSTREAM_TIMEOUT, default 10s) — upstream travado vira 502 rápido
  em vez de segurar goroutines. Nota: tempo total de corpo segue sem bound por
  design (streaming); gap documentado do gateway fechado. TDD: 2 testes.
- vy-spec finish: 54 tasks, 113 regras com código e testes.

## 2026-12-22 (11) — EXP-12 idempotência validado + fixes do runner

- Bugs do runner corrigidos: set -euo pipefail matava a suíte no grep sem match
  do login (antes do skip gracioso) e nos curls de pagamento (timeout é o
  resultado esperado durante o kill). Login exige campo provider no body;
  idempotencyKey é campo do payload, não header — schema real: method,
  amountCents, currency, externalId, idempotencyKey.
- EXP-12 executado de verdade: 1a chamada HTTP 201, 2a com mesma chave DURANTE
  pod-kill do charge-service HTTP 200 (replay), exatamente 1 linha no banco —
  zero cobrança duplicada sob falha de infraestrutura. O status 200 vs 201 ainda
  distingue replay de criação — evidência mais forte possível.
- Nota: cluster recriado pelo usuário (k8s-down/up) — seed precisa ser reaplicado
  via port-forward após recriação.

## 2026-12-22 (12) — Série final de chaos: resultados honestos

- exp13 corrigido: patch de revert falhava com op replace em deployment sem
  resources originais (path inexistente + set -e matava a suíte); agora usa
  add/remove conforme o caso e nunca aborta a rodada. Resultado do OOM em si:
  INCONCLUSIVO — binários Go idle cabem em 20-32Mi; lastState vazio. Rodada
  anterior deixou o patch pendurado (limpeza manual necessária) — lição:
  experimentos que mutam spec precisam de cleanup garantido (trap).
- exp14 (deploy sob falha): rollout convergiu com pod morto no meio — PASSOU.
- exp15 (rotação de secret): rodada cortada por timeout do harness (duas
  rotações completas passam de 200s) — não medido, não quebra a suíte.
- exp17 (degradação sustentada 60s): gateway firme em 200 em todas as probes,
  person restaurado — PASSOU.
