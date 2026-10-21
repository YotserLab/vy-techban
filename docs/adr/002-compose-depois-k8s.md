# ADR-002: Docker Compose em dev, Kubernetes para Chaos Engineering

- **Status:** aprovada (2026-10-20)
- **Contexto:** o estudo de Chaos Engineering exige orquestração real, mas
  k8s desde o dia zero adiciona fricção à fase de construção dos serviços.
- **Decisão:** desenvolvimento e validação funcional em Docker Compose;
  migração para k3s/kind na fase de chaos, com Chaos Mesh (kill de pods,
  latência, partições, faults de DNS).
- **Consequências:** desde já, serviços devem ser 12-factor (config via
  env, health endpoints, graceful shutdown) para que a migração a k8s seja
  só de manifestos, não de código.
