# HANDOFF — VY TechBan MS

Estado atual e próximo passo. Detalhes em `LOGWORK.md`, `docs/ROADMAP.md`
e `docs/ARCHITECTURE.md`.

## Estado

- **Versão:** 0.1.0 (`pkg/version`).
- **Spec vy-spec (adoção completa):** `spec/` cobre os 18 serviços consolidados em 13 domínios; gate `check --plan` OK, 108 regras com código e teste, 48/48 tarefas concluídas, rastreabilidade completa e validação reversa em 100% (16/16 blocos). As duas ondas GoF estão concluídas no núcleo financeiro/comercial.
- **Reestruturação GoF:** CONCLUÍDA no núcleo adotado — Builder em
  propostas/contratos, Factory de famílias sandbox de meios de pagamento,
  Strategy de fees/MDR, Command durável para transações/estornos no
  JetStream e Template Method nos pipelines de liquidação/reconciliação.
  Captura agora grava pagamento `captured` + capture + outbox em uma única
  transação; estorno sandbox é completo, assíncrono e idempotente.
  Decisões em `docs/adr/009-gof-domain-patterns.md` e desenho gerado em
  `spec/DESIGN.md`.
- **Segunda onda GoF:** CONCLUÍDA — State explícito no ciclo de vida de
  pagamentos, Chain of Responsibility na validação de comandos, Mediator
  para colaboradores da saga de settlement e Decorator na composição de
  retry/circuit breaker/métricas HTTP. Sem mudança intencional de
  comportamento; padrões sem evidência real de domínio foram explicitamente
  rejeitados. Decisões em `docs/adr/010-gof-second-wave.md`.
- **Adoção completa vy-spec:** CONCLUÍDA — edge, identity, tenancy,
  equipment, benefits, notification, audit e whitelabel foram adicionados
  aos domínios já adotados. Contratos HTTP e de eventos principais e a exceção
  real de eventos de authn/authz/audit estão documentados em `spec/plan.yaml`;
  relatórios gerados em `spec/SPEC.md` e `spec/DESIGN.md`. Não houve mudança
  de comportamento nesta etapa, apenas especificação, rastreabilidade e testes
  mínimos de cobertura.
- **Limitação herdada:** `pkg/platform/migrate.go` é forward-only; as migrations
  existentes não têm mecanismo operacional de rollback. Isso não foi alterado
  na adoção e deve ser tratado como decisão arquitetural separada, se desejado.
- **Fase A (fundação):** concluída — 18 serviços hexagonais, platform
  compartilhado, compose com observabilidade.
- **Fase B (borda):** CONCLUÍDA — vertical slice + stack completa em
  Docker: 6 containers de infra + 18 serviços via
  `make services` (podman-compose, ver ADR-011) com override `deploy/compose.sandbox.yaml`.
  Login → JWT → rotas autenticadas → outbox → JetStream → trace
  distribuído no Jaeger, tudo validado. `e2e-smoke.sh` passa.
- **Fase C (domínio core):** CONCLUÍDA — person, commercial, equipment,
  whitelabel e notification (este é o primeiro consumer NATS: durable
  JetStream consumer, Nack para redelivery).
- **Fase D (motor financeiro):** CONCLUÍDA — wallet (ledger imutável),
  charge (payments+captures idempotentes), debit, link (checkout público
  `/pay/{token}`), vault (tokenização sem PAN), settlement
  (receivables→runs→crédito no wallet via REST, reconciliação,
  antecipação), audit (consumer de todos `*_EVENTS`, trilha imutável),
  benefits e products (com cross-check de person via REST).
- **Fase E (canais/integração):** CONCLUÍDA — `ResilientClient`
  (breaker+retry+métricas) em todos os clientes internos; ledger
  idempotente por `payment_id` (`0003_wallet.sql`); WebSocket
  `/api/v1/realtime?token=` com fan-out NATS por tenant; **3 frontends
  separados** (ADR-007): `web/apps/{backoffice,portal,superapp}` +
  `web/shared/`, servidos pelo gateway em `/`, `/portal/`, `/app/`;
  canvas "Malha ao vivo" no backoffice; dashboard `vyms-overview` no
  Grafana. **Backlog de endpoints fake zerado** — todas as sections
  consomem APIs reais (sweep de 2026-10-22).
- **Produto (revisão completa 2026-10-22):** superapp = banco digital
  (saldo/extrato/pix/agenda/pontos/produtos); portal = dashboard de
  adquirente (recebíveis/liquidações/antecipação/links/vendas/
  reconciliação); backoffice = 12 abas reais (incl. kanban CRM,
  auditoria, branding); **white-label runtime** (BrandProvider aplica
  brand.* do tenant em CSS vars); **checkout público** `/pay/{token}`
  (página embutida no gateway + `GET /api/v1/pay/{token}` preview);
  central de notificações no AppShell; Malha ao vivo com anel de
  status/latência + modal de detalhe (`GET /platform/status/{svc}`).
- **Modo demo:** `make demo` (stack + `scripts/demo-seed.sh` — tenant
  `demo`, admin@demo.local/Demo1234!, ~150 registros: marca, refs,
  pessoas, parceiros, propostas em todos os status, pagamentos,
  recebíveis, liquidação, links usados, planos, marketplace, pontos,
  contratos, terminais, manutenção). `make services` = limpo.
- **Fix crítico:** replay de `idempotencyKey` em payments/pay retornava
  500 (scan de NULL no LEFT JOIN captures) — corrigido e validado
  (replay retorna mesmo id + `replayed:true`).
- **Acesso externo:** o navegador do usuário está em outra máquina da
  LAN — usar `http://192.168.7.15:18087` (não `localhost`). Gateway de
  referência atual: `gateway-v11` (manual, rede `deploy_default`,
  `WEB_DIR=/web` bind-mount de `web/dist`). Deploy-* containers
  recebem binário novo via `docker cp` + `restart` (buildkit do
  sandbox não executa RUN — fora do sandbox, `make services` normal).
- **Fase F (Kubernetes + Chaos Engineering):** CONCLUÍDA — manifestos
  declarativos estruturados com Kustomize em `deploy/k8s/` (namespace
  `vyms`, config/secrets, infraestrutura completa com Postgres 17 e
  NATS JetStream, 18 microsserviços com readiness e liveness probes,
  recursos e réplicas); scripts `k8s-cluster.sh` e `run-chaos.sh`;
  alvos `make k8s-up`, `make k8s-down` e `make chaos`; 4 experimentos
  Chaos Mesh implementados (`exp1-pod-kill-person`,
  `exp2-network-delay-authn`, `exp3-nats-loss`, `exp4-postgres-partition`);
  GameDay completo documentado em `docs/chaos/GAMEDAY.md`; ADR-008
  registrada em `docs/adr/008-kubernetes-e-chaos-mesh.md`.
- **Commits:** `f9680dd` fundação+slice, `dc78ab4` person, `9220ac5`
  commercial, `99d84d0` fase C restante+D, `0447576` fase E,
  `95a3abc` LiveMap, `708f094`+`b560468` fixes SPA, `79fe8f1` split
  3 frontends, `570944a`/`97f869d` visual+tailwind, `6007088`
  superapp+portal reais, `a82532d` backoffice completo, `17fd913`
  white-label, `4f694df` anel de status+modal.

## Ambiente validado (DevBox LXC → Docker remoto)

- DevBox é LXC não privilegiado: **podman rootless não funciona**
  (gid_map bloqueado; exigiria `features: nesting=1` no host PVE).
- Caminho validado em 2026-12-20: Docker daemon remoto
  `DOCKER_HOST=tcp://192.168.7.16:2375` (já exportado no shell) +
  `make demo COMPOSE=docker-compose` (v2.27 standalone instalado).
- Endpoints ficam no **host remoto**, não em localhost:
  gateway `http://192.168.7.16:8080`; seed precisa de
  `GATEWAY`/`PROVIDER_URL`/`AUTHN_URL` → `http://192.168.7.16:PORTA`.
- Volume pgdata antigo: recovery lento no boot (healthcheck pode
  expirar — esperar healthy e repetir `docker-compose up -d`); bancos
  de serviços novos (audit, settlement, whitelabel) foram criados à
  mão porque o init-databases.sql só roda na 1ª inicialização.
- Validado: 24/24 containers Up, readyz 200, seed 150/0 falhas,
  login JWT + endpoints autenticados + SPA 200.

## Ambiente validado (workaround de sandbox)

- O daemon não aplica caps padrão, não executa RUN no buildkit e não
  mata containers. Solução completa em:
  - `deploy/compose.sandbox.yaml` — `cap_drop ALL`, caps mínimas no
    Postgres, imagens `vyms/*`, `!override` em portas conflitantes;
  - `scripts/build-images.sh` — gera `vyms/<svc>:0.1.0` (scratch).
- Host já tinha processos em 8080/18080 e containers `vyms-*`/`pgt`/
  `natst` manuais em 8101/8102/8110/8088 — imortais neste sandbox;
  containers do compose também são alcançáveis pelos IPs da rede
  `deploy_default` (ex.: gateway `172.21.x.x:8080`).

## Publicação no GitHub

- Publicado em 2026-12-20: `git@github.com:YotserLab/vy-techban` (**public**,
  remote `origin`, 29 commits no `main`).
- SSH autentica como `c4tom` via `vy-github.com` ou
  `GIT_SSH_COMMAND='ssh -i ~/.ssh/id_ed25519_devbox -o IdentitiesOnly=yes'`
  (`core.sshCommand` aponta para socket de agent do root inexistente).

## Estado — infra/dev (2026-12-22)

- **Build dev otimizado (ADR-012):** builder stage único compartilhado + cache
  mounts + `.dockerignore`; `make services` ~23s end-to-end, rebuild incremental ~12s.
- **Feature 004-graceful-shutdown FINISHED** (EDG-R10): shutdown de telemetria
  com deadline (OTEL_SHUTDOWN_TIMEOUT=2s) e drain HTTP bounded (HTTP_SHUTDOWN_TIMEOUT=3s)
  em `pkg/platform` — corrige a causa raiz dos SIGKILLs no `make down` (flush OTLP
  sem deadline com collector morto). Validação live pendente com binários rebuildados.
- **Kubernetes (kind+podman rootless) operacional:** cluster `vy-techban`,
  27/27 pods Running, gateway em http://localhost:18088 (`make k8s-up`).
  Gotchas em LOGWORK: podman 6 quebra `kind get clusters` (detecção via
  `podman container inspect`), `kind load` só via image-archive, porta 18080
  é do vy-browser_mcp.
- **Nada commitado nesta sessão** — working tree acumula ADR-012, k8s e 004;
  commit/PR é prioridade antes de continuar.

## Próximo passo sugerido

1. **Testes de Contrato (Contract Testing):** OpenAPI spec gerada ou
   Pact entre serviços internos (item aberto do roadmap).
2. **Carga e Benchmarking:** Testes de carga com k6/Vegeta em
   endpoints críticos (ledger/wallet e pagamentos/charge) sob condições de
   alta concorrência.
3. **Decisões abertas do case:** Avaliar migração de hot-paths internos
   para gRPC (ADR-006) ou cache Redis para sessões authn quando houver
   carga real.
