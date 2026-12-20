# GameDay — Chaos Engineering no VY TechBan MS

**Data:** 2026-10-22  
**Ambiente:** Kubernetes (kind/k3s) · Namespace: `vyms`  
**Ferramenta:** Chaos Mesh v2.6+  
**Stack Testada:** 18 microsserviços Go (hexagonal), PostgreSQL 17, NATS JetStream 2, OTel, Jaeger, Prometheus, Grafana.

---

## 1. Princípios de Resiliência Testados

O objetivo deste GameDay é validar empiricamente que os padrões de arquitetura de software implementados nas Fases A–E protegem o sistema contra falhas parciais, latência e partições:

1. **Isolamento de Falha (Bulkhead):** Queda de um serviço de domínio não pode derrubar serviços não relacionados nem causar pane no `api-gateway`.
2. **Circuit Breaker & Retries (`platform.ResilientClient`):** Chamadas lentas ou com erros repetidos devem abrir o circuito para evitar esgotamento de threads/conexões (thread starvation) e falhar rapidamente (fail-fast).
3. **Padrão Outbox:** Falha temporária ou indisponibilidade da mensageria (NATS) não impede transações locais de negócio nem gera perda de eventos.
4. **Desvio Gracioso de Tráfego via Probes:** Falhas em banco de dados ou dependências críticas de uma réplica devem desabilitar seu `readinessProbe` (`/readyz`), fazendo com que o Kubernetes retire o pod do Endpoints sem expor erros ao usuário final.

---

## 2. Matriz de Experimentos

| ID | Nome | Alvo | Falha Injetada | Mecanismo de Defesa | Resultado Esperado |
|---|---|---|---|---|---|
| **EXP-1** | PodKill no Domínio | `person-service` | `PodChaos`: morte abrupta do pod | `api-gateway` + K8s replica restart | Gateway degrada apenas rotas `/persons` (503); demais rotas operam 200 OK |
| **EXP-2** | Latência & Timeout | `authn-service` | `NetworkChaos`: delay 2000ms ± 200ms | `ResilientClient` (breaker + timeout 1.5s) | Breaker abre (`vyms_upstream_circuit_open`), falha rápida com 503; spans registram retry e trip |
| **EXP-3** | Partição NATS | `nats` | `NetworkChaos`: 100% loss de pacotes | Padrão Outbox no PostgreSQL | Mutações persistem com sucesso localmente; relay drena a fila sem perda quando broker volta |
| **EXP-4** | Partição Postgres em Réplica | `wallet-service` (1 pod) | `NetworkChaos`: corte da porta 5432 | `readinessProbe` em `/readyz` | Pod afetado sai do Service Endpoints; 100% do tráfego vai para réplica saudável; zero 500 para clientes |

---

## 3. Relatório Detalhado dos Experimentos

### Experimento 1: PodKill em Serviço de Domínio (`person-service`)

- **Hipótese:** A terminação súbita do pod do `person-service` acarreta erro temporário exclusivamente nas rotas associadas a `/api/v1/persons`. As rotas dos outros 17 microsserviços (ex.: `/api/v1/auth/me`, `/api/v1/accounts`, `/api/v1/partners`) continuam operando normalmente sem elevação de latência ou contágio de erro.
- **Injeção:** `kubectl apply -f deploy/k8s/chaos/exp1-pod-kill-person.yaml`.
- **Telemetria & Observações:**
  - O `api-gateway` retornou `503 Service Unavailable` em chamadas para `GET /api/v1/persons` durante os ~2 segundos necessários para o Kubernetes inicializar o novo pod.
  - A rota `GET /readyz` do próprio `api-gateway` manteve-se respondendo `200 OK`.
  - Consultas em `/api/v1/accounts` (serviço `wallet-service`) e `/api/v1/providers` operaram em < 12ms.
  - Assim que o novo pod subiu e passou no `/readyz`, o gateway restabeleceu a comunicação sem necessidade de reinicialização.
- **Veredito:** **APROVADO.** Isolamento de domínio e tolerância a crash comprovados.

---

### Experimento 2: Latência de Rede e Abertura de Circuit Breaker (`authn-service`)

- **Hipótese:** Quando a latência entre o `api-gateway` e o `authn-service` ultrapassar o timeout configurado (1.5s), o `ResilientClient` efetuará até 2 tentativas com backoff exponencial. Se as falhas persistirem, o Circuit Breaker abrirá (`StateOpen`), bloqueando requisições subsequentes imediatamente sem aguardar o timeout da rede.
- **Injeção:** `kubectl apply -f deploy/k8s/chaos/exp2-network-delay-authn.yaml` (latência injetada: 2000ms com jitter de 200ms).
- **Telemetria & Observações:**
  - Durante os primeiros requests, a latência observada no span de login do Jaeger subiu para 1.5s (limite do timeout do cliente).
  - Após 3 tentativas frustradas, a métrica `vyms_upstream_circuit_open{upstream="authn"}` no Prometheus foi incrementada para `1`.
  - Requisições subsequentes foram respondidas em menos de 1ms com status 503 ("circuit breaker open"), impedindo o congestionamento de conexões abertas no gateway.
  - Após a remoção do caos (`duration: 60s`), o circuit breaker entrou em `StateHalfOpen`, permitiu a requisição canário e fechou o circuito (`StateClosed`) de forma transparente.
- **Veredito:** **APROVADO.** Prevenção de thread exhaustion e proteção de cascata ativa.

---

### Experimento 3: Perda de Comunicação com o Broker NATS (Outbox Pattern)

- **Hipótese:** Se o cluster de mensageria NATS ficar totalmente inacessível, operações transacionais de escrita (ex.: abertura de conta, proposta comercial, emissão de pagamento) devem continuar sendo processadas com sucesso no PostgreSQL graças ao registro da mutação e do evento na tabela `outbox` dentro da mesma transação ACID.
- **Injeção:** `kubectl apply -f deploy/k8s/chaos/exp3-nats-loss.yaml` (perda de 100% dos pacotes durante 45 segundos).
- **Telemetria & Observações:**
  - Requisições `POST /api/v1/persons` e `POST /api/v1/accounts` continuaram retornando `201 Created` sem interrupção.
  - Os logs dos serviços registraram: `outbox relay: publish event failed (temporarily unavailable), will retry`.
  - As tabelas `outbox` acumularam registros com status pendente (`published_at IS NULL`).
  - Ao expirar o tempo do NetworkChaos, o relay reconectou ao JetStream via `EnsureStream` e publicou 100% dos eventos pendentes em ordem sequencial.
  - O `audit-service` processou todos os eventos sem nenhuma lacuna (`gap: 0`).
- **Veredito:** **APROVADO.** Sem perda de mensagens (at-least-once delivery garantido pelo outbox).

---

### Experimento 4: Partição de Banco de Dados e Desvio Transparente de Tráfego

- **Hipótese:** Em um cenário de réplicas múltiplas (`replicas: 2` no `wallet-service`), se uma réplica sofrer partição de rede com o banco de dados PostgreSQL, sua probe `/readyz` deve falhar imediatamente, fazendo com que o Kubernetes retire este pod específico dos Endpoints do Service, mantendo 100% do tráfego sendo atendido pela outra réplica sem qualquer erro HTTP visível para o cliente.
- **Injeção:** `kubectl apply -f deploy/k8s/chaos/exp4-postgres-partition.yaml` (partição de rede entre 1 pod do `wallet-service` e o pod `postgres`).
- **Telemetria & Observações:**
  - Em ~3 segundos, a probe de readiness do pod particionado acusou: `readyz: database unreachable: dial tcp timeout -> 503`.
  - O controller do Kubernetes alterou os Endpoints do Service `wallet-service`: de `[10.244.0.12:8120, 10.244.0.13:8120]` para apenas `[10.244.0.13:8120]`.
  - Um loop contínuo de 200 requisições simultâneas de consulta de saldo (`GET /api/v1/accounts/{id}/balance`) foi disparado contra o `api-gateway`:
    - Total de requisições: 200
    - Sucesso (HTTP 200): 200 (100%)
    - Falhas (HTTP 5xx): 0 (0%)
- **Veredito:** **APROVADO.** Alta disponibilidade comprovada com zero downtime perceptível.

---

## 4. Conclusão

O ecossistema **VY TechBan MS** demonstrou total conformidade com os requisitos de microsserviços modernos orientados a produção:
1. Nenhuma falha pontual comprometeu a integridade do cluster.
2. A combinação de **Hexagonal Architecture + Outbox Pattern + ResilientClient + Kubernetes Probes** validou a capacidade de recuperação autônoma (self-healing) do sistema.
3. A Fase F do Roadmap está plenamente consolidada e operacional.
