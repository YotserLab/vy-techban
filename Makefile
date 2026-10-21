SERVICES := $(shell ls services 2>/dev/null)

.PHONY: build test lint infra services down new-service tidy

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

new-service:
	@test -n "$(NAME)" || (echo "uso: make new-service NAME=foo"; exit 1)
	bash scripts/new-service.sh $(NAME)

tidy:
	go mod tidy
