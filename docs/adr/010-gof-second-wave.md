# ADR-010: Segunda onda de padrões GoF sem completude artificial

Data: 2026-12-15
Status: aceita

## Contexto

Depois da ADR-009, ainda havia pontos estruturais nos quais a complexidade
estava crescendo dentro de métodos ou structs monolíticas: transições de
pagamento distribuídas entre fluxo manual e estorno, validação de comandos
concentrada em um único método, coordenação da saga de settlement acoplada
aos passos do pipeline e resiliência HTTP implementada como um cliente
monolítico.

Ao mesmo tempo, o catálogo GoF não deve ser aplicado por completude. Vários
padrões não têm sinal de domínio suficiente neste case e criariam indireção
sem benefício operacional ou de leitura.

## Decisão

Adotar uma segunda onda limitada a quatro padrões com evidência estrutural
real:

- **State** em `charge-service`: estados explícitos de `Payment` possuem as
  transições manuais e a capacidade de estorno. A transição atômica continua
  sendo aplicada pelo repositório para preservar concorrência e tenant.
- **Chain of Responsibility** em `charge-service`: validadores de comandos
  são compostos em uma cadeia ordenada usada antes do enqueue e depois da
  entrega pelo JetStream.
- **Mediator** em `settlement-service`: um mediador de domínio coordena
  store, wallet creditor e charge reader. Os Template Methods existentes
  continuam responsáveis pela ordem fixa dos pipelines.
- **Decorator** em `pkg/platform`: transporte JSON, circuit breaker, retry e
  métricas são wrappers compostáveis. `ResilientClient` passa a montar essa
  composição sem alterar timeouts, número de tentativas, classificação de
  erros ou comportamento de circuit breaker.

Os demais padrões GoF ficam explicitamente fora desta onda: Singleton,
Prototype, Flyweight, Interpreter, Memento, Visitor, Bridge, Composite,
Iterator, Factory Method e Adapter como nova reestruturação. Adapter já está
coberto conceitualmente pela arquitetura hexagonal; os demais não têm
necessidade demonstrada ou são arriscados para este case.

## Consequências

Positivas:

- Guards de ciclo de vida ficam explícitos e compartilhados entre entrada
  manual e processamento de estorno.
- Validação de comandos pode crescer por responsabilidade sem inflar um
  único método.
- A saga de settlement mantém colaboradores independentes e mais fáceis de
  testar isoladamente.
- Retry, circuit breaker e métricas passam a ter responsabilidades separadas,
  preservando a semântica de resiliência já validada em chaos engineering.

Custos aceitos:

- Mais tipos pequenos em `charge`, `settlement` e `pkg/platform`.
- O mediador é deliberadamente fino: ele coordena colaboradores, mas não vira
  um process manager nem substitui a aplicação/serviço de domínio.
- O padrão Decorator permanece interno à plataforma compartilhada; ele não é
  um framework obrigatório para novos adapters de domínio.

## Garantias preservadas

- Nenhuma transição de pagamento aceita passa a ser aceita ou rejeitada de
  forma diferente.
- Comandos continuam validados antes de publicar e ao serem despachados;
  redelivery permanece idempotente.
- A ordem claim → credit → confirm e a compensação para `scheduled` ficam
  inalteradas.
- GET/HEAD continuam retentáveis, POST só retenta via contrato idempotente,
  4xx não retenta e circuito aberto não alcança o upstream.

## Revisitar quando

- O ciclo de vida de pagamentos ganhar comportamento suficiente para exigir
  ações por estado além de guards de transição.
- A validação de comandos precisar de dependências externas ou validação
  assíncrona.
- Settlement evoluir para process manager/saga orchestration independente.
- gRPC ou service mesh mover parte da resiliência para fora do processo.
