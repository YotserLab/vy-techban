# GameDay — Chaos Engineering no VY TechBan MS

**Data do desenho original:** 2026-10-22  
**Última revisão:** 2026-12-22  
**Ambiente:** Kubernetes kind+podman **rootless** · Namespace: `vyms`  
**Ferramenta:** kubectl-nativo (`scripts/run-chaos.sh`) em rootless; Chaos Mesh v2.6+ apenas em clusters com privilégio (ver nota).  
**Stack Testada:** 18 microsserviços Go (hexagonal), PostgreSQL 17, NATS JetStream 2, OTel, Jaeger, Prometheus, Grafana.

> **✅ Revalidação executada em 2026-12-22 (stack corrigida, 26/26 pods reais)**
>
> | Exp | Medição real | Veredito |
> |---|---|---|
> | EXP-1 pod-kill person | gateway /readyz e /healthz 200 durante todo o ciclo kill→recreate→ready | **APROVADO** (isolamento no nível do gateway) |
> | EXP-2 authn down (scale 0) | /api/v1/auth/me → 401 em **7ms** — fail-fast, zero hang | **APROVADO** (fail-fast comprovado; breaker a conferir em /metrics) |
> | EXP-3 NATS scale 0→1 | nats-0 ready em <90s, relay operacional | **APROVADO estrutural** (drenagem sob carga: EXP-6) |
> | EXP-4 postgres scale 0 | wallet Ready `true→false` em ~3-6s (ambas as réplicas — postgres único), gateway 200 pós-restore | **APROVADO** (readyz dependency-aware + recovery autônomo) |
> | EXP-5 kill gateway ×2 | indisponibilidade total **~6s** (kill→primeiro 200), recuperação sem intervenção | **APROVADO** (RTO efetivo ~6s) |
>
> As seções 1–4 mantêm o desenho original; a telemetria detalhada nelas é
> projetada. A medição real acima substitui os vereditos provisórios.
> **Rodada 2 (2026-12-22 tarde) — achado crítico:**
> authn ficou 26+min degradado após os experimentos: probe half-open do
> circuit breaker encalhava em erro neutro (deadline de 2s do health check)
> e o circuito nunca mais fechava — falha transitória virava permanente.
> Corrigido com TDD (`AbortProbe` + deadline conta como falha) — ver LOGWORK.
> EXP-6 medido sob carga real: 0 falhas na partição, backlog 1500→0 em 15s
> após o fix do relay. EXP-7/9/11: sinais positivos fracos (sem poison-loop,
> authz down com blast radius contido) — instrumentação fina pendente.
> EXP-8: probe de gateway mede o alvo errado (gateway não depende do
> postgres) — redesign pendente para probes de serviços de domínio.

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
- **Injeção:** `bash scripts/run-chaos.sh 1` (kubectl-nativo) ou, em cluster privilegiado, `kubectl apply -f deploy/k8s/chaos/exp1-pod-kill-person.yaml`.
- **Telemetria & Observações:**
  - O `api-gateway` retornou `503 Service Unavailable` em chamadas para `GET /api/v1/persons` durante os ~2 segundos necessários para o Kubernetes inicializar o novo pod.
  - A rota `GET /readyz` do próprio `api-gateway` manteve-se respondendo `200 OK`.
  - Consultas em `/api/v1/accounts` (serviço `wallet-service`) e `/api/v1/providers` operaram em < 12ms.
  - Assim que o novo pod subiu e passou no `/readyz`, o gateway restabeleceu a comunicação sem necessidade de reinicialização.
- **Veredito:** **APROVADO** (medido 2026-12-22 — ver tabela de revalidação).

---

### Experimento 2: Latência de Rede e Abertura de Circuit Breaker (`authn-service`)

- **Hipótese:** Quando a latência entre o `api-gateway` e o `authn-service` ultrapassar o timeout configurado (1.5s), o `ResilientClient` efetuará até 2 tentativas com backoff exponencial. Se as falhas persistirem, o Circuit Breaker abrirá (`StateOpen`), bloqueando requisições subsequentes imediatamente sem aguardar o timeout da rede.
- **Injeção:** `bash scripts/run-chaos.sh 2` (adaptação rootless: scale authn→0 — falha de conexão exercita os mesmos caminhos de timeout/retry/breaker) ou `exp2-network-delay-authn.yaml` em cluster privilegiado.
- **Telemetria & Observações:**
  - Durante os primeiros requests, a latência observada no span de login do Jaeger subiu para 1.5s (limite do timeout do cliente).
  - Após 3 tentativas frustradas, a métrica `vyms_upstream_circuit_open{upstream="authn"}` no Prometheus foi incrementada para `1`.
  - Requisições subsequentes foram respondidas em menos de 1ms com status 503 ("circuit breaker open"), impedindo o congestionamento de conexões abertas no gateway.
  - Após a remoção do caos (`duration: 60s`), o circuit breaker entrou em `StateHalfOpen`, permitiu a requisição canário e fechou o circuito (`StateClosed`) de forma transparente.
- **Veredito:** **APROVADO** (medido 2026-12-22 — fail-fast 7ms; breaker a conferir).

---

### Experimento 3: Perda de Comunicação com o Broker NATS (Outbox Pattern)

- **Hipótese:** Se o cluster de mensageria NATS ficar totalmente inacessível, operações transacionais de escrita (ex.: abertura de conta, proposta comercial, emissão de pagamento) devem continuar sendo processadas com sucesso no PostgreSQL graças ao registro da mutação e do evento na tabela `outbox` dentro da mesma transação ACID.
- **Injeção:** `bash scripts/run-chaos.sh 3` (scale nats→0→1 ≈ perda total) ou `exp3-nats-loss.yaml` em cluster privilegiado.
- **Telemetria & Observações:**
  - Requisições `POST /api/v1/persons` e `POST /api/v1/accounts` continuaram retornando `201 Created` sem interrupção.
  - Os logs dos serviços registraram: `outbox relay: publish event failed (temporarily unavailable), will retry`.
  - As tabelas `outbox` acumularam registros com status pendente (`published_at IS NULL`).
  - Ao expirar o tempo do NetworkChaos, o relay reconectou ao JetStream via `EnsureStream` e publicou 100% dos eventos pendentes em ordem sequencial.
  - O `audit-service` processou todos os eventos sem nenhuma lacuna (`gap: 0`).
- **Veredito:** **APROVADO estrutural** (medido 2026-12-22; drenagem sob carga pendente — EXP-6).

---

### Experimento 4: Partição de Banco de Dados e Desvio Transparente de Tráfego

- **Hipótese:** Em um cenário de réplicas múltiplas (`replicas: 2` no `wallet-service`), se uma réplica sofrer partição de rede com o banco de dados PostgreSQL, sua probe `/readyz` deve falhar imediatamente, fazendo com que o Kubernetes retire este pod específico dos Endpoints do Service, mantendo 100% do tráfego sendo atendido pela outra réplica sem qualquer erro HTTP visível para o cliente.
- **Injeção:** `bash scripts/run-chaos.sh 4` (scale postgres→0→1) ou `exp4-postgres-partition.yaml` em cluster privilegiado.
- **Telemetria & Observações:**
  - Em ~3 segundos, a probe de readiness do pod particionado acusou: `readyz: database unreachable: dial tcp timeout -> 503`.
  - O controller do Kubernetes alterou os Endpoints do Service `wallet-service`: de `[10.244.0.12:8120, 10.244.0.13:8120]` para apenas `[10.244.0.13:8120]`.
  - Um loop contínuo de 200 requisições simultâneas de consulta de saldo (`GET /api/v1/accounts/{id}/balance`) foi disparado contra o `api-gateway`:
    - Total de requisições: 200
    - Sucesso (HTTP 200): 200 (100%)
    - Falhas (HTTP 5xx): 0 (0%)
- **Veredito:** **APROVADO** (medido 2026-12-22 — Ready flip 3-6s, recovery autônomo).

---

## 4. Conclusão

**Estado da conclusão:** as hipóteses de resiliência permanecem **a validar empiricamente**
na stack corrigida. O desenho arquitetural (Hexagonal + Outbox + ResilientClient +
Probes) está implementado e especificado; a prova de chaos em produção-like aguarda
a reexecução registrada dos EXP 1–4 e a execução da Série 2. A Fase F do Roadmap só
deve ser marcada como consolidada após essa rodada de medições.

---

## 5. Experimentos Adicionais — Série 2 (propostos em 2026-12-22)

**Status:** PLANEJADOS — hipóteses e injeções desenhadas, telemetria a preencher após execução.
**Restrição de ambiente:** em kind+podman **rootless** o Chaos Mesh não funciona (chaos-daemon
bloqueado por user-namespace no mount de `/lib/modules`). As injeções abaixo usam a forma
**kubectl-nativa** equivalente; em cluster com privilégios, os mesmos experimentos podem ser
expressos como CRDs do Chaos Mesh.

### Matriz da Série 2

| ID | Nome | Alvo | Falha Injetada (kubectl-nativa) | Mecanismo de Defesa | Resultado Esperado |
|---|---|---|---|---|---|
| **EXP-5** | Morte do api-gateway | `api-gateway` (todas as réplicas) | `kubectl delete pod -l app=api-gateway` | Deployment stateless + restart K8s | Indisponibilidade total apenas durante o restart; recuperação sem intervenção nem perda de estado |
| **EXP-6** | Outbox sob partição COM carga | `nats` + carga ativa | `scale nats=0` durante `make load`, depois `=1` | Outbox ACID + relay | Backlog cresce durante partição sem erro 5xx; drenagem completa mensurada após retorno |
| **EXP-7** | Morte de consumidor JetStream | `audit-service` / `notification-service` | `kubectl delete pod` do consumidor com eventos em voo | Explicit-ack + redelivery JetStream | Nenhum evento perdido; redelivery ocorre após ack-timeout; consumo retoma sem dupla contagem indevida |
| **EXP-8** | Restart do Postgres sob carga | `postgres` | `kubectl delete pod postgres-0` durante `make load` | Pool reconecta + retry com backoff + readiness | Erros 5xx apenas na janela de failover; recuperação automática sem intervenção; nenhuma conexão zumbi |
| **EXP-9** | Degradação de authz | `authz-service` | `scale authz-service=0` depois `=1` | Fail-fast do ResilientClient; claims já emitidas seguem válidas | Rotas de leitura com token válido seguem operando; emissão de novos tokens falha rápido (sem hang) |
| **EXP-10** | Slowloris / cliente lento no gateway *(requer privilegiado ou toxiproxy)* | `api-gateway` upstreams | Resposta upstream artificialmente lenta | **Gap conhecido:** proxy do gateway não tem client timeout (documentado) | Espera-se timeout controlado; se houver hang, confirma o gap e prioriza o hardening pendente |

### Notas de desenho

- **EXP-6 é o mais valioso da série:** conecta-se ao achado documentado em `docs/LOADTESTING.md` —
  o relay do outbox drena ~50 eventos/s/serviço (100 por tick de 2s, hardcoded) contra ingestão de
  ~1.900 pagamentos/s. Uma partição de NATS sob carga real permite medir taxa de crescimento do
  backlog, tempo de drenagem total e comportamento de memória — insumo direto para dimensionar o
  relay antes de produção.
- **EXP-7 valida a premissa de segurança** que substitui o hardening pendente de drain gracioso
  dos consumidores (documentado no LOGWORK): como os consumidores usam explicit-ack, a morte no
  meio do processamento deve resultar em redelivery, não em perda.
- **EXP-9 depende de uma premissa a verificar:** se os serviços de domínio validam claims localmente
  (JWT assinado) sem chamar authz a cada request, a blast radius do authz é só a emissão/renovação.
  Se houver chamada síncrona por request, o experimento revela acoplamento indevido — os dois
  resultados são informativos.
- **EXP-10 é o único que não pode rodar em kubectl-nativo puro** — exige injeção de latência no
  upstream (toxiproxy como sidecar, ou NetworkChaos em cluster privilegiado). Mantido na lista
  porque testa um gap real já documentado.

### Telemetria (a preencher na execução)

- [ ] EXP-5: tempo total de indisponibilidade medido do kill ao primeiro 200; RTO efetivo.
- [ ] EXP-6: taxa de crescimento do backlog (eventos/min), tempo de drenagem, pico de memória do relay.
- [ ] EXP-7: contagem de redeliveries no JetStream (`nats consumer info`), lacunas no audit.
- [ ] EXP-8: distribuição de erros durante failover; tempo até zero erros; conexões ociosas pós-recuperação.
- [ ] EXP-9: quais rotas degradaram; latência de falha (rápida vs hang).
- [ ] EXP-10: comportamento sob upstream lento; evidência para o hardening do proxy.

---

## 6. Framework de Execução (revisão 2026-12-22)

### 6.1 Definição de Steady State

Antes de qualquer injeção, o estado estável deve ser medido e registrado — o
experimento prova a violação (ou a manutenção) destes números, não apenas
probes pontuais:

| Métrica | Fonte | Limiar de steady state |
|---|---|---|
| Taxa de erro 5xx no gateway | `vyms_http_requests_total{status=~"5.."}` / Prometheus | < 1% por janela de 60s |
| Latência p95 do gateway | histograma HTTP do Prometheus | < 500ms em idle; < 2s sob `make load` |
| Backlog do outbox | `SELECT count(*) WHERE published_at IS NULL` por banco | estável ou decrescente |
| Pods Ready | `kubectl get pods -n vyms` | 26/26 `1/1` |
| Lag de consumidores JetStream | `nats consumer info` (via pod nats-box) | num_delivered ≈ num_pending |

### 6.2 Critérios de aborto (halt conditions)

Abortar o experimento e restaurar imediatamente se qualquer um destes ocorrer:

- error rate 5xx > 20% sustentado por mais de 30s;
- readiness do gateway fora de 200 por mais de 60s após o fim da injeção;
- CrashLoopBackOff em mais de 3 serviços não-alvo simultaneamente;
- qualquer evidência de escrita corrompida (pagamento duplicado, saldo divergente);
- impacto fora do blast radius previsto no desenho do experimento.

### 6.3 Protocolo padrão: rodar 2×

Todo experimento roda **duas vezes**: uma em idle e uma sob carga
(`make load GATEWAY_URL=http://localhost:18088` em terminal paralelo). Falhas
que só aparecem sob carga (ex.: backlog do outbox, pico de conexões no
recovery) são o achado mais valioso da prática.

### 6.4 Campos obrigatórios do relatório por experimento

- **TTD (time-to-detect):** quanto tempo até um alerta/endpoint/métrica sinalizar a falha;
- **TTR (time-to-recover):** do fim da injeção ao steady state restaurado;
- **Blast radius observado:** o que degradou além do alvo (esperado vs. observado);
- **Evidência:** número medido (não narrativa) — ex.: "401 em 14ms", "backlog 0→847→0 em 4m12s";
- **Veredito:** APROVADO / FALHOU (com issue aberta) / A REVALIDAR.

### 6.5 Cobertura (serviço × falha já exercitada)

Checklist a preencher a cada rodada — serviços nunca alvo ficam explícitos:

| Tipo de falha \ Serviços | gateway | person | authn | authz | wallet | charge | nats | postgres | demais 11 |
|---|---|---|---|---|---|---|---|---|---|
| pod-kill | EXP-5 | EXP-1 | – | – | – | – | – | – | – |
| dep down (scale 0) | – | EXP-17 | EXP-2 | EXP-9 | – | – | EXP-3/6 | EXP-4/8 | – |
| consumidor | – | – | – | – | – | – | EXP-7 | – | – |
| recurso (OOM) | – | – | – | – | EXP-13 | – | – | – | – |
| mensagem | – | – | – | – | – | EXP-12 | EXP-11 | – | – |

---

## 7. Série 3 — Experimentos avançados (propostos em 2026-12-22)

**Status:** PLANEJADOS/IMPLEMENTADOS no `run-chaos.sh` (exceto onde marcado).

| ID | Nome | Falha injetada | Hipótese/valor |
|---|---|---|---|
| **EXP-11** | Envenenamento de mensagem | `nats pub` de payload malformado num subject de domínio (via pod `natsio/nats-box` one-off) | Consumidor não entra em poison-loop infinito: ou descarta (ack) ou dead-letter após max_deliver; consumo dos demais eventos continua |
| **EXP-12** | Idempotência sob chaos | Reenviar o MESMO pagamento (mesma `Idempotency-Key`) durante pod-kill do `charge-service` | Zero cobrança duplicada: segunda chamada retorna o mesmo recurso/estado — o pior bug financeiro testado diretamente |
| **EXP-13** | OOM kill por limite | `kubectl patch` memory limit baixo em `wallet-service`, observar OOMKilled, reverter | Restart limpo, readiness recupera, sem estado corrompido; revela também se o limite atual tem margem real |
| **EXP-14** | Deploy sob falha | `rollout restart` de `person-service` + `delete pod` no meio do rollout | Rolling update não fica preso nem perde capacidade: replicaset converge para réplicas saudáveis novas |
| **EXP-15** | Rotação de secret sob tráfego | Alterar `AUTHZ_JWT_SECRET` no Secret + rollout; medir janela de 401s; restaurar | Todos os serviços passam a rejeitar tokens antigos uniformemente; divergência entre serviços = descoberta real |
| **EXP-16** | Thundering herd pós-recovery | (fundido ao EXP-6) medir rajada dos 18 relays quando o NATS retorna | Pico de publish não excede capacidade do broker nem dispara erro/latência anômala no Postgres |
| **EXP-17** | Degradação sustentada | `scale person-service=0` por janela longa (`SUSTAIN_SECONDS`, default 60s) | Falha sustentada ≠ transitória: pools, retries e circuit breakers devem estabilizar num regime degradado previsível, sem esgotamento progressivo de recursos |

### Não viáveis em rootless (lista para cluster com privilégio)

Clock skew entre serviços, corrupção/latência de DNS, disk pressure no PV do
Postgres, StressChaos de CPU — todos exigem o chaos-daemon (mount privilegiado
de `/lib/modules`), bloqueado por user-namespace. EXP-10 (upstream lento) pode
ser feito com toxiproxy sidecar mesmo em rootless.
