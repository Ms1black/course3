.PHONY: help up down test vet migrate-up migrate-down
help:
	@echo "up / down: start / stop local stack"
	@echo "test / vet: check Go API"
	@echo "migrate-up / migrate-down: apply / revert database schema"
up:
	docker compose -f infrastructure/compose.yaml up -d --build
down:
	docker compose -f infrastructure/compose.yaml down
test:
	cd apps/api && go test -race ./...
vet:
	cd apps/api && go vet ./...
migrate-up:
	docker compose -f infrastructure/compose.yaml run --rm migrate
migrate-down:
	docker compose -f infrastructure/compose.yaml run --rm migrate down
