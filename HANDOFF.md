# HANDOFF — VY TechBan MS

Estado atual e próximo passo. Detalhes em `LOGWORK.md`, `docs/ROADMAP.md`
e `docs/ARCHITECTURE.md`.

## Estado

- **Versão:** 0.1.0 (`pkg/version`).
- **Fase A (fundação):** concluída — 18 serviços hexagonais, platform
  compartilhado, compose com observabilidade.
- **Fase B (borda):** CONCLUÍDA — vertical slice + stack completa em
  Docker: 6 containers de infra + 18 serviços via
  `docker-compose -f deploy/compose.yaml -f deploy/compose.sandbox.yaml up -d`.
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
- **Commits:** `f9680dd` fundação+slice, `dc78ab4` person, `9220ac5`
  commercial, `99d84d0` fase C restante+D, `0447576` fase E,
  `95a3abc` LiveMap, `708f094`+`b560468` fixes SPA, `79fe8f1` split
  3 frontends, `570944a`/`97f869d` visual+tailwind, `6007088`
  superapp+portal reais, `a82532d` backoffice completo, `17fd913`
  white-label, `4f694df` anel de status+modal.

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

## Próximo passo sugerido

1. **Fase F — Chaos Engineering**: kind/k3s com as imagens `vyms/*` +
   Chaos Mesh. Experimentos prontos para medir: pod-kill (readiness +
   degradação no gateway), network delay (breaker abre →
   `vyms_upstream_circuit_open` no dashboard), perda de mensagens NATS
   (outbox relay reenvia), partição Postgres (readyz flipa).
2. Backlog restante (legítimo, sem serviço): `support/tickets`,
   `backoffice/metrics`, `crm/regional`, `reports/fees` — decidir se
   viram serviço ou ficam fora do case (UI não chama mais nenhum).
