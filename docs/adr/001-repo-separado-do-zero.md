# ADR-001: Reescrita do zero em repositório separado

- **Status:** aprovada (2026-10-20)
- **Contexto:** o monólito modular em `../vy-techban` (v0.8.0) já implementa
  a maior parte do domínio com 49 testes. A decisão era entre extrair
  serviços gradualmente (strangler fig) ou reescrever.
- **Decisão:** repositório separado (`vy-techban-ms`), código novo do zero.
- **Consequências:** o monólito permanece funcional como referência de
  regras de negócio e SPA de canais; sem débito de migração, mas todo
  domínio precisa ser portado conscientemente. O case valoriza aprendizado
  sobre velocidade de entrega.
