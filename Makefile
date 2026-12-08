.PHONY: help up down test test-race vet migrate-up migrate-down
help:
	@echo "laptop: open API, Swagger, metrics and Grafana on this Mac"
	@echo "up / down: start / stop local stack"
	@echo "test / vet: check Go API"
	@echo "test-race: check Go API with race detector (requires C compiler)"
	@echo "migrate-up / migrate-down: apply / revert database schema"
up:
	docker compose -f infrastructure/compose.yaml up -d --build
down:
	docker compose -f infrastructure/compose.yaml down
test:
	go -C apps/api test ./...
test-race:
	go -C apps/api test -race ./...
vet:
	go -C apps/api vet ./...
migrate-up:
	docker compose -f infrastructure/compose.yaml run --rm migrate
migrate-down:
	docker compose -f infrastructure/compose.yaml run --rm migrate down 1

.PHONY: laptop
laptop:
	@bash infrastructure/macos/laptop.sh
