# ADR-005: Arquitetura hexagonal dentro de cada serviço

- **Status:** aprovada (2026-10-20)
- **Contexto:** o monólito é em camadas (handler → store concreto → db);
  regras de negócio vivem misturadas ao SQL em `internal/store`. Reescrever
  do zero permite adotar ports & adapters sem custo de refatoração.
- **Decisão:** layout fixo por serviço:
  `internal/domain` (tipos e regras puras, sem I/O) → `internal/ports`
  (interfaces driving e driven) → `internal/adapters/{httpapi,postgres,
  nats}`. Domínio nunca importa adapter; wiring só em `cmd/<svc>/main.go`.
- **Consequências:** domínio testável sem banco nem rede; adapters de
  sandbox (produtos financeiros, dispatch) implementam portas driven;
  troca SQLite↔Postgres ou fake↔real vira troca de adapter.
