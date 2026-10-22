# ADR-007: Três frontends separados (backoffice, portal, superapp)

## Status

Aceito — 2026-10-22.

## Contexto

A arquitetura de referência (TechBan) prevê canais distintos:
backoffice interno, portal do parceiro e superapp do cliente final. Na Fase E
a SPA do monólito foi portada como app único (`web/`) com abas por canal —
decisão provisória registrada como aberta no ROADMAP.

## Decisão

Split em **3 apps Vite separados** dentro do mesmo repositório:

```
web/
  shared/                 # lib comum: api.ts, roles, components, sections, styles
  apps/
    backoffice/           # base "/" — todas as abas administrativas
    portal/               # base "/portal/" — canal do parceiro
    superapp/             # base "/app/" — canal do cliente final
  dist/                   # build combinado: /, /portal/, /app/
```

- Cada app tem `index.html`, `vite.config.ts` e `src/` próprios (entry fino).
- Código compartilhado via alias `@shared` → `web/shared/` (sem pacote npm
  separado: os apps compartilham `package.json` e `node_modules` na raiz de
  `web/`).
- O gateway serve o `dist` combinado em `WEB_DIR`; `spaHandler` resolve
  fallback por ancestral mais próximo (`/app/x` → `/app/index.html`).
- `SessionGate` (em `shared/components`) concentra o ciclo de sessão comum
  (login, restore, invite, logout) — cada canal monta seu shell.

## Consequências

- Builds e portas dev independentes (13700/13710/13720); deploy único via
  gateway (mesma origem, sem CORS).
- Seções de canal saem do backoffice: Portal e Superapp deixam de ser abas
  administrativas — cada canal expõe só o que lhe pertence.
- Futuro: os apps podem ganhar pipelines/deploys separados sem mover código.
