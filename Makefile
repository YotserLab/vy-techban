SERVICES := $(shell ls services 2>/dev/null)

.PHONY: build test lint infra services down demo demo-reset new-service tidy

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
	docker-compose -f deploy/compose.yaml up -d postgres nats otel-collector prometheus grafana jaeger

services:
	docker-compose -f deploy/compose.yaml up -d --build

down:
	docker-compose -f deploy/compose.yaml down

# Sobe a stack e popula o tenant demo (Aurora Pay). Aguarda /readyz do
# gateway responder 200 (retry até ~90s) antes de rodar o seed.
demo: services
	@echo "aguardando gateway /readyz..."
	@ok=0; for i in $$(seq 1 45); do \
		code=$$(curl -s -o /dev/null -w '%{http_code}' "$${GATEWAY:-http://localhost:18087}/readyz"); \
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
