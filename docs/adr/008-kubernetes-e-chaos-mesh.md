# ADR-008: Kubernetes e Chaos Engineering (Fase F)

- **Status:** Aprovada (2026-10-22)
- **Contexto:**
  Conforme planejado na ADR-002, o desenvolvimento e a validação funcional inicial dos 18 microsserviços foram conduzidos em Docker Compose. Para validar resiliência em escala de produção — mitigação de falhas em cascata, abertura de circuit breakers, tolerância a partições de rede e alta disponibilidade com balanceamento automático — foi necessária a transição para orquestração em Kubernetes com experimentos automatizados via Chaos Mesh.

- **Decisão:**
  1. **Estrutura de Manifestos:** Organização declarativa em `deploy/k8s/` gerenciada via **Kustomize**, dividida em:
     - `00-namespace.yaml`: namespace isolado `vyms` com injeção automática do Chaos Mesh habilitada (`chaos-mesh.org/inject: enabled`).
     - `01-config.yaml`: ConfigMap compartilhado (`vyms-config`) com endpoints e discovery de serviços internos (`<svc>.vyms.svc.cluster.local`) e Secrets (`vyms-secrets`).
     - `02-infra/`: StatefulSets e Deployments para infraestrutura (Postgres com init dos 17 bancos, NATS JetStream persistente, Jaeger OTLP, OTel Collector, Prometheus e Grafana).
     - `03-services/`: Deployments e Services para os 18 microsserviços com `readinessProbe` em `/readyz` e `livenessProbe` em `/healthz`, além de requests/limits de recursos.
  2. **Chaos Mesh:** Instalação e execução de 4 experimentos automatizados em `deploy/k8s/chaos/`:
     - Exp 1: `PodChaos` (pod-kill) em serviço de domínio (`person-service`);
     - Exp 2: `NetworkChaos` (delay 2s + jitter) entre gateway e `authn-service` para exercitar `ResilientClient`, retries com backoff e abertura do circuit breaker;
     - Exp 3: `NetworkChaos` (loss 100%) no broker NATS para validar o padrão Outbox (continuidade de operações no banco e relay assíncrono garantido pós-recuperação);
     - Exp 4: `NetworkChaos` (partição de banco) em réplica de `wallet-service` para validar flip do `/readyz` e desvio transparente de tráfego pelo kube-proxy/EndpointSlice.
  3. **Zero Código Adicional:** Como os serviços foram construídos aderentes aos 12 fatores (variáveis de ambiente, portas parametrizáveis, probes de saúde e graceful shutdown), a migração para Kubernetes foi 100% via infraestrutura e manifestos, sem refatoração no Go.

- **Consequências:**
  - Stack pronta para execução em clusters locais leves (`kind`, `k3s`) ou clusters de cloud (EKS/GKE/AKS).
  - Comportamento de resiliência e failover comprovado em GameDay (`docs/chaos/GAMEDAY.md`).
