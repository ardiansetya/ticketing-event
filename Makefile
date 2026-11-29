COMPOSE = docker compose -f deploy/docker-compose.yml $(if $(wildcard .env),--env-file .env,)
GO_PKGS = ./pkg/... ./gateway/... ./auth/... ./event/... ./order/... ./payment/... ./notification/...

.PHONY: up down reset test lint migrate replay-dlq smoke logs

up: ## build the backend image and start everything
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

reset: ## drop all data and queues (needed after changing ORDER_TTL or RETRY_DELAYS)
	$(COMPOSE) down -v

test:
	cd be && go test $(GO_PKGS)

lint:
	cd be && go vet $(GO_PKGS)
	cd fe && pnpm lint

migrate: ## migrations are embedded and run on service start; restarting applies new ones
	$(COMPOSE) restart auth event order payment notification

replay-dlq: ## make replay-dlq QUEUE=notification.order_paid
	cd be && go run ./pkg/cmd/replay-dlq -queue $(QUEUE)

smoke: ## end-to-end contract check against the running gateway (expiry case needs ORDER_TTL=30s)
	cd fe && node scripts/smoke.mjs http://localhost:8080

logs:
	$(COMPOSE) logs -f --tail 50
