# Arquitetura — VY TechBan Microsserviços

Versão: 0.1.0 · Estado: fundação

Reimplementação do VY TechBan seguindo a arquitetura de 4 camadas da
arquitetura de referência. O monólito em `../vy-techban` é a referência
de regras de negócio; aqui as fronteiras são físicas (processos e bancos
separados), não apenas de pacote.

## Visão em camadas

```
================== 1. CANAIS ==================
[ Superapp ]  [ Portal Rep. ]  [ Backoffice PSP/WL ]  [ POS/SmartPOS ]
   React SPA (a portar do monólito, ou SPAs separadas — decisão aberta)
                      | HTTPS / WebSocket (futuro)
================== 2. BORDA ==================
[ api-gateway ]  roteamento · rate limit · request-id · TLS
      |-> [ authn-service ]  login · sessões · MFA TOTP · convites
      |-> [ authz-service ]  roles→scopes · grants · introspecção
================== 3. DOMÍNIO ==================
 Motor Financeiro          Gestão & Backoffice        Agregadores
 [ wallet-service ]        [ provider-service ]       [ benefits-service ]
 [ charge-service ]        [ person-service ]         [ products-service ]
 [ debit-service ]         [ commercial-service ]     [ link-service ]
 [ vault-service ]         [ equipment-service ]      [ notification-service ]
================== 4. DADOS / LIQUIDAÇÃO / GOVERNANÇA ==================
[ settlement-service ]  recebíveis · runs · reconciliação · antecipação ·
                        porta de adquirente
[ audit-service ]       consumidor de eventos · trilha imutável · exports
[ whitelabel-service ]  settings versionadas · provider_refs · manutenção
                       +
 PostgreSQL: um banco por serviço · NATS JetStream: barramento de eventos
```

## Catálogo de serviços

| Serviço | Camada | Domínio (ref. monólito) | Banco próprio |
|---|---|---|---|
| api-gateway | borda | router.go + middleware | — |
| authn-service | borda | users, sessions, MFA, invites | `authn` |
| authz-service | borda | roles→scopes, account grants | `authz` |
| provider-service | domínio | providers, partners, tenancy | `provider` |
| person-service | domínio | persons, relationships | `person` |
| commercial-service | domínio | representatives, proposals, tariffs, offers, crm_leads | `commercial` |
| equipment-service | domínio | assets, terminals POS/SmartPOS | `equipment` |
| wallet-service | domínio | accounts, ledger entries | `wallet` |
| charge-service | domínio | payments, captures e estornos sandbox idempotentes | `charge` |
| debit-service | domínio | recurring_debits | `debit` |
| vault-service | domínio | tokenização (Cofre PCI) — sandbox | `vault` |
| benefits-service | domínio | points, plans (TechBanMais) | `benefits` |
| products-service | domínio | seguros/capitalização/crédito | `products` |
| link-service | domínio | payment_links + /pay/{token} | `link` |
| notification-service | domínio | notifications, dispatch | `notification` |
| settlement-service | dados | receivables, runs, reconciliação, antecipação | `settlement` |
| audit-service | dados | audit_events, exports, compliance log | `audit` |
| whitelabel-service | dados | settings, provider_refs, maintenance | `whitelabel` |

18 unidades (gateway não mantém estado). Serviços pequenos podem ser
fundidos depois; a granularidade fina é proposital para o estudo.

## Padrões de comunicação

- **Externo → borda:** HTTPS REST. O gateway é o único ponto de entrada.
- **Borda → domínio:** REST interno com timeout + retry + circuit breaker.
  gRPC interno é decisão aberta (ADR-006).
- **Assíncrono:** NATS JetStream. Convenção de eventos:
  `<dominio>.<entidade>.<evento>` (ex.: `charge.payment.captured`). Comandos
  internos duráveis usam `<dominio>.command.<tipo>` no stream do próprio
  serviço e nunca substituem o outbox de eventos de domínio.
- **Autenticação:** `authn` emite token de sessão; `authz` emite claims
  assinadas (escopo + tenant). Hot path valida localmente — sem chamada
  por request; `authz` também expõe introspecção para revogação.
- **Tempo real:** WebSocket no gateway é item futuro (notificações push).

## Padrões GoF de domínio

Os padrões abaixo são costuras internas dos bounded contexts, não frameworks
compartilhados nem herança entre serviços (ADR-009):

- **Builder:** `commercial-service` constrói propostas e `products-service`
  constrói contratos apenas depois das invariantes obrigatórias.
- **Factory:** `charge-service` seleciona a família sandbox de adquirente por
  meio de pagamento (`card`, `pix`, `boleto`) sem acoplar a orquestração a
  implementações futuras.
- **Strategy:** fees de produto, antecipação e MDR sandbox são algoritmos
  injetáveis. O MDR padrão é zero porque não há tabela real homologada.
- **Command:** transações assíncronas e estornos completos são enfileirados
  em `charge.command.*` no stream JetStream do próprio `charge-service`;
  consumer durável usa ack explícito e handlers idempotentes.
- **Template Method:** `settlement-service` fixa os esqueletos de liquidação
  e reconciliação, mantendo passos de saga/compensação explícitos e testáveis.
- **State:** `charge-service` representa estados de pagamento como objetos
  explícitos que possuem guards de transição manual e capacidade de estorno;
  o repositório continua aplicando a transição atomicamente (ADR-010).
- **Chain of Responsibility:** comandos `charge.command.*` passam por uma
  cadeia ordenada de validadores antes do enqueue e novamente no dispatch,
  preservando as mesmas rejeições de entrada (ADR-010).
- **Mediator:** `settlement-service` coordena store, wallet creditor e charge
  reader por um mediador de domínio; os pipelines Template Method continuam
  donos da ordem fixa da saga e da reconciliação (ADR-010).
- **Decorator:** `pkg/platform` compõe transporte JSON, circuit breaker,
  retry e métricas como wrappers de resiliência sem alterar a semântica de
  timeout, retry ou circuito já validada (ADR-010).

Os demais padrões GoF não são adotados por completude: sem variação real de
domínio, padrões como Singleton, Flyweight, Interpreter ou Memento seriam
indireção artificial neste case.

## Padrões de dados

- **Database-per-service:** nenhum serviço acessa banco alheio. Dados de
  outro domínio chegam via API ou evento.
- **Outbox:** mutação + registro de evento na mesma transação; relay
  publica no JetStream. Garante entrega sem dual-write.
- **Tenant:** `provider_id` em toda tabela de domínio e todo evento.
- **Migrations:** goose, pasta `services/<svc>/migrations/`.

## Resiliência e observabilidade

- `/healthz` (liveness) e `/readyz` (readiness: DB + NATS) em todo serviço.
- OTel traces propagados via headers HTTP e metadata NATS; métricas
  Prometheus por serviço; logs JSON correlacionados por request-id/trace.
- Timeouts obrigatórios, retry com backoff, circuit breaker em chamadas
  entre serviços.
- Esses pontos são exatamente os alvos do estudo de Chaos Engineering
  (fase final — ver ROADMAP).

## Segurança

- Sandbox: nenhum adapter chama rede externa; produtos financeiros usam
  implementações determinísticas, como no monólito.
- `vault-service` é a fronteira PCI do case: tokeniza referências; nunca
  persiste PAN. (No monólito era decisão pendente — aqui vira serviço.)
- Secrets via env/secret store; nunca em código, logs ou eventos.
- Dados empresariais e de usuários são entrada não confiável: validação
  no serviço dono, nunca só no gateway.
