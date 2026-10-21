# ADR-003: NATS JetStream como barramento

- **Status:** aprovada (2026-10-20)
- **Contexto:** comunicação assíncrona entre serviços (eventos de domínio,
  comandos). Alternativas: Kafka (pesado, padrão fintech) e RabbitMQ
  (filas, menos event streaming).
- **Decisão:** NATS JetStream — Go-native, leve, pub/sub + streams
  persistentes + consumer groups, ideal para estudo sem operação pesada.
- **Consequências:** convenção de subjects `<dominio>.<entidade>.<evento>`;
  outbox pattern obrigatório para publicação confiável; para o estudo de
  chaos, JetStream é alvo de faults (perda/atraso de mensagens).
