# ADR-004: Granularidade fina — um serviço por caixa do diagrama

- **Status:** aprovada (2026-10-20)
- **Contexto:** o diagrama de referência tem ~15 caixas de domínio.
  Alternativas: 5-7 serviços agrupados (mais barato de operar) ou um por
  caixa (mais fiel, mais caro).
- **Decisão:** granularidade fina — catálogo de 18 unidades em
  `docs/ARCHITECTURE.md`. Fusões posteriores são admitidas via ADR se um
  serviço se provar fino demais (ex.: candidates naturais: whitelabel,
  debit).
- **Consequências:** mais boilerplate (mitigado por `scripts/new-service.sh`
  e `pkg/platform`), mais valor didático, e cada fronteira fica
  explicitamente testável sob chaos.
