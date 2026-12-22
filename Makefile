SERVICES := $(shell ls services 2>/dev/null)
COMPOSE ?= podman-compose

# Host onde os containers rodam: localhost ou o hostname de DOCKER_HOST
# quando remoto (tcp://192.168.x.x:2375 -> 192.168.x.x). Permite que o
# seed e a sonda de /readyz alcancem um daemon remoto sem export manual.
ifneq ($(filter tcp://%,$(DOCKER_HOST)),)
DOCKER_HOSTNAME := $(firstword $(subst :, ,$(patsubst tcp://%,%,$(DOCKER_HOST))))
else
DOCKER_HOSTNAME := localhost
endif
GATEWAY ?= http://$(DOCKER_HOSTNAME):8080
PROVIDER_URL ?= http://$(DOCKER_HOSTNAME):8110
AUTHN_URL ?= http://$(DOCKER_HOSTNAME):8101
export GATEWAY PROVIDER_URL AUTHN_URL

.PHONY: build test lint infra services down demo demo-reset new-service tidy dev k8s-up k8s-down chaos load

build:
	@for s in $(SERVICES); do \
		echo "building $$s"; \
		go build -o bin/$$s ./services/$$s/cmd/$$s || exit 1; \
	done

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l services pkg cmd 2>/dev/null)" || (gofmt -l services pkg; exit 1)

infra:
	$(COMPOSE) -f deploy/compose.yaml up -d postgres nats otel-collector prometheus grafana jaeger

# O builder stage do Dockerfile é compartilhado por todos os serviços.
# Pre-aquecemos com UM build serial: os demais builds paralelos do compose
# só correm o stage final (cópia do binário) porque o cache já está quente.
services:
	$(COMPOSE) -f deploy/compose.yaml build api-gateway
	$(COMPOSE) -f deploy/compose.yaml up -d --build

down:
	$(COMPOSE) -f deploy/compose.yaml down -t 2

# Sobe o ambiente de desenvolvimento completo em containers (infra + servicos,
# sem seed). Use `make demo` para subir com o tenant demo populado.
dev: infra services
	@echo "stack dev no ar; gateway em http://localhost:8080 — 'make demo' semeia o tenant Aurora Pay"

# Sobe a stack e popula o tenant demo (Aurora Pay). Aguarda /readyz do
# gateway responder 200 (retry até ~90s) antes de rodar o seed.
demo: services
	@echo "aguardando gateway /readyz..."
	@ok=0; for i in $$(seq 1 45); do \
		code=$$(curl -s -o /dev/null -w '%{http_code}' "$(GATEWAY)/readyz"); \
		[ "$$code" = "200" ] && { ok=1; break; }; \
		sleep 2; \
	done; \
	[ "$$ok" = 1 ] || { echo "gateway não respondeu /readyz em ~90s"; exit 1; }
	bash scripts/demo-seed.sh

# Repopula do zero sem derrubar volumes: seeda um tenant novo
# (demo-<timestamp>) em vez de apagar o existente.
demo-reset:
	bash scripts/demo-seed.sh --tenant demo-$$(date +%s)

new-service:
	@test -n "$(NAME)" || (echo "uso: make new-service NAME=foo"; exit 1)
	bash scripts/new-service.sh $(NAME)

tidy:
	go mod tidy

k8s-up:
	bash scripts/k8s-cluster.sh

k8s-down:
	kubectl delete -k deploy/k8s/ --ignore-not-found=true

chaos:
	bash scripts/run-chaos.sh all

TOTAL ?= 1000
WORKERS ?= 16

# Carga/chaos escalonável pela API do gateway (docs/LOADTESTING.md).
load:
	go build -o bin/loadseed ./cmd/loadseed
	./bin/loadseed -total $(TOTAL) -workers $(WORKERS)
