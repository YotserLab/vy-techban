# ADR-011: podman-compose como runtime da stack de desenvolvimento

Data: 2026-12-16
Status: aceita

## Contexto

A estação de desenvolvimento é uma máquina Fedora Atomic sem Docker: o
binário `docker` é um shim para `/usr/bin/podman`, não existe daemon dockerd
nem socket em `/var/run/docker.sock`, e `docker-compose` (que procura a API
do Docker) falha ao subir a stack. A ferramenta de compose instalada é
`podman-compose` 1.6.x, daemonless, que já suporta `depends_on` com
`condition: service_healthy` — recurso usado pela compose file do projeto.

A ADR-002 escolheu "compose primeiro, Kubernetes depois" sem fixar a
implementação do runtime de compose.

## Decisão

Adotar `podman-compose` como ferramenta padrão de orquestração local em
desenvolvimento, mantendo o arquivo no formato Compose inalterado
(`deploy/compose.yaml` e overrides). O Makefile passa a usar a variável
`COMPOSE ?= podman-compose`, permitindo override pontual
(`make dev COMPOSE=docker-compose`) em estações com Docker real.

## Consequências

- `make infra`, `make services`, `make dev`, `make demo` e `make down`
  funcionam sem daemon e sem socket rootless configurado.
- Nenhuma mudança na compose file: healthchecks, depends_on com
  `service_healthy`, builds multi-serviço e volumes seguem iguais.
- Resolução de nomes entre containers depende do aardvark-dns do podman
  (padrão em instalações modernas); redes criadas pelo compose suportam
  descoberta por nome de serviço.
- `docker-compose` continua utilizável via override `COMPOSE=` onde houver
  daemon Docker; os scripts de k8s (`build-images.sh`, `k8s-cluster.sh`)
  usam o binário `docker`, que nesta estação é shim de podman.
- Em dev, a descoberta de serviços e as portas publicadas permanecem as
  mesmas; nenhuma regra de negócio ou contrato é afetada.
- Pré-requisito de host: `fs.inotify.max_user_instances` acima do default
  (128) — IDEs e containers rootless dividem a cota do usuário e o jaeger
  falha ao criar o watcher da UI quando ela se esgota. Recomendado 512+.
