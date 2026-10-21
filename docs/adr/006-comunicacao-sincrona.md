# ADR-006: Comunicação síncrona interna — REST agora, gRPC em avaliação

- **Status:** aberta (proposta 2026-10-20)
- **Contexto:** o diagrama de referência indica "gRPC e mensageria" entre
  microsserviços. gRPC traz contratos fortes e HTTP/2, mas exige toolchain
  protobuf e dobra a superfície de API (REST externo + proto interno).
- **Decisão provisória:** consultas síncronas internas via REST com
  contratos JSON versionados (`/internal/v1/...`, não expostas no gateway);
  tracing OTel propaga contexto igualmente. gRPC será reavaliado quando
  houver chamada interna quente (ex.: authz no hot path) que justifique
  o ganho de latência/serialização.
- **Consequências:** menos toolchain no início; se adotado depois, proto
  fica em `api/proto/` e os ports já isolam a troca de transporte.
