COMPOSE := docker compose
.PHONY: test-integration up down clean logs ps migrate seed load-test verify test

up:
	$(COMPOSE) up -d --build --wait api-gateway
down:
	$(COMPOSE) --profile tools down
clean:
	$(COMPOSE) --profile tools down -v
logs:
	$(COMPOSE) logs -f --tail=100
ps:
	$(COMPOSE) ps
migrate:
	$(COMPOSE) run --rm migrate-inventory
	$(COMPOSE) run --rm migrate-order
seed:
	$(COMPOSE) exec -T inventory-db psql -v ON_ERROR_STOP=1 -U inventory -d inventory_db < deployments/seed/inventory.sql
load-test:
	$(COMPOSE) run --rm k6
verify:
	$(COMPOSE) exec -T order-db psql -U orders -d order_db -c "SELECT count(*) AS active_orders, count(*) <= 100 AS no_oversell FROM orders WHERE status <> 'CANCELLED';"
test:
	go vet ./... && go test ./...
test-integration:
	docker run --rm --network flashsale_default -v "$(CURDIR):/src" -w /src -e TEST_REDIS_ADDR=redis:6379 golang:1.26-alpine go test -count=1 -v ./services/inventory-service/...
