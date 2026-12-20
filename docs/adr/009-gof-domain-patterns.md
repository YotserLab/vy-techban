# ADR-009: Padrões GoF como costuras internas de domínio

Data: 2026-12-15
Status: aceita

## Contexto

O case já usava hexagonal architecture, outbox, state machines e repository,
mas alguns pontos de variação continuavam embutidos em métodos longos ou
construção direta de agregados. A reestruturação solicitada precisava elevar
a clareza arquitetural sem enfraquecer as garantias de NATS JetStream,
idempotência, isolamento por tenant e transação de outbox.

## Decisão

Adotar padrões GoF apenas como costuras internas dos bounded contexts:

- **Builder** em `commercial-service` e `products-service` para construir
  propostas e contratos válidos antes da persistência.
- **Factory** em `charge-service` para criar famílias sandbox de meios de
  pagamento (`card`, `pix`, `boleto`) atrás de uma fábrica de adquirente.
- **Strategy** para cálculo de taxas: MDR sandbox zero em `charge-service`,
  fee determinística de produto em `products-service` e cálculo linear de
  antecipação em `settlement-service`.
- **Command** em `charge-service` para enfileirar transações e estornos
  completos em subjects `charge.command.*` no stream JetStream do próprio
  serviço.
- **Template Method** em `settlement-service` para fixar os pipelines de
  liquidação e reconciliação, mantendo passos de saga explícitos.

Não usar herança nem classes-base compartilhadas entre serviços. Cada padrão
é implementado com interfaces pequenas e composição dentro do domínio dono.

## Consequências

Positivas:

- Variações futuras de adquirente, MDR e fee não exigem reescrever a
  orquestração de pagamentos.
- Invariantes de construção ficam testáveis sem depender de HTTP ou banco.
- Redelivery de comandos é segura porque a execução usa chaves de
  idempotência e restrições únicas.
- A saga de liquidação mantém a ordem claim → credit → confirm explícita e
  testável.

Custos aceitos:

- Mais tipos pequenos e wiring nos cinco serviços adotados.
- O stream continua nomeado `CHARGE_EVENTS` por compatibilidade, embora
  também carregue comandos `charge.command.*` filtrados por consumer durável.
- A strategy de MDR é estruturalmente zero-fee até existir uma tabela real
  homologada; nenhuma taxa de produção foi inventada.

## Garantias preservadas

- Mutações de estado continuam gravando eventos no outbox na mesma transação.
- Captura registra pagamento capturado, capture e eventos de outbox em uma única transação.
- O relay continua publicando eventos de domínio no JetStream.
- Comandos são publicados com message id e consumidos por durable consumer
  com ack explícito; falhas transitórias recebem `Nak` para redelivery.
- Estorno é completo, sandbox e atômica com a transição do pagamento para
  `refunded`; estornos parciais continuam fora de escopo.

## Revisitar quando

- Existir contrato real de adquirente ou tabela homologada de MDR.
- Estornos parciais, chargebacks ou webhooks de adquirente entrarem no escopo.
- Houver necessidade de separar streams de comandos e eventos sem overlap de
  subjects em uma migração planejada do JetStream.
