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
- **Fase E (canais/integração):** parcial — E2E financeiro completo
  validado via gateway (fluxo person→wallet→charge→link público→vault→
  settlement→audit). Falta: SPA, WebSocket, circuit breaker/retry nos
  clientes internos.
- **Fix recente:** `platform.RunMigrations` agora trata comentários SQL
  antes de dividir statements (bug real: `;` em comentário quebrava o
  `0002_wallet.sql`).
- **Commits:** `f9680dd` fundação+slice, `dc78ab4` person, `9220ac5`
  commercial; fases C restante+D no commit seguinte.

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

1. Circuit breaker + retry/backoff padronizados em
   `pkg/platform/httpclient.go` — pré-requisito para os experimentos de
   caos terem o que medir (timeouts, degradação, recuperação).
2. Fase E restante: SPA portada + WebSocket no gateway.
3. Dashboards Grafana para métricas dos serviços + painel de tracing.
4. Fase F: kind/k3s com as imagens `vyms/*` + Chaos Mesh (pod-kill,
   network delay, perda de mensagens NATS, partição Postgres).
