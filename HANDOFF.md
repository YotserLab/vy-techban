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
  Grafana. Backlog honesto: ~10 endpoints de canal sem serviço
  (seções renderizam vazio) — ver ROADMAP.
- **Acesso externo:** o navegador do usuário está em outra máquina da
  LAN — usar `http://192.168.7.15:18087` (não `localhost`). Gateway de
  referência atual: `gateway-v11` (manual, rede `deploy_default`,
  `WEB_DIR=/web` bind-mount de `web/dist`).
- **Commits:** `f9680dd` fundação+slice, `dc78ab4` person, `9220ac5`
  commercial, `99d84d0` fase C restante+D, `0447576` fase E,
  `95a3abc` LiveMap, `708f094`+`b560468` fixes SPA.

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
2. Backlog de canais: endpoints sem serviço (portal/portfolio,
   backoffice/metrics, support/tickets etc.) — decidir se vira serviço
   novo ou fica fora do case.
