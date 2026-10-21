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
- **Fase C (domínio core):** em andamento — `person-service` e
  `commercial-service` CONCLUÍDOS (ambos com outbox → JetStream, rotas
  autenticadas via gateway, E2E validado). Offers/marketplace realocados
  para benefits/products (escopo `catalog:*`). Próximos: equipment,
  whitelabel, notification.
- **Demais 12 serviços:** skeletons saudáveis (health + estrutura), sem
  domínio.
- **Commits:** `f9680dd` fundação+slice, `dc78ab4` person-service;
  commercial-service ainda não commitado.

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

1. Commit do person-service (Fase C parcial).
2. Fase C continua: `commercial-service` (representatives, proposals,
   tariffs), `equipment-service`, `whitelabel-service`,
   `notification-service` — seguindo o padrão do person-service.
3. Dashboards Grafana para métricas dos serviços + painel de tracing.
4. Fase F antecipada opcional: kind/k3s com as imagens `vyms/*`.
