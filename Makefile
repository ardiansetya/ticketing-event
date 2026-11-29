COMPOSE = docker compose -f deploy/docker-compose.yml $(if $(wildcard .env),--env-file .env,)
GO_PKGS = ./pkg/... ./gateway/... ./auth/... ./event/... ./order/... ./payment/... ./notification/... ./analytics/...
DOMAIN_PKGS = ./pkg/broker/ ./order/internal/model/ ./gateway/internal/service/ ./gateway/internal/router/ \
	$(foreach s,order event auth payment notification analytics,./$(s)/internal/service/)

.PHONY: up down reset test test-unit cover lint migrate replay-dlq smoke loadtest logs

up: ## build the backend image and start everything (app, rabbitmq, mailpit, prometheus, grafana)
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

reset: ## drop all data and queues (needed after changing ORDER_TTL or RETRY_DELAYS)
	$(COMPOSE) down -v

test: ## unit + integration tests (integration tests start containers via testcontainers; needs Docker)
	cd be && go test -p 2 $(GO_PKGS)

test-unit:
	cd be && go test -short $(GO_PKGS)

cover: ## domain coverage (PRD target >= 70%)
	cd be && go test -p 2 -coverprofile=cover.out $(DOMAIN_PKGS) && go tool cover -func=cover.out | tail -1

lint:
	cd be && go vet $(GO_PKGS)
	cd fe && pnpm lint

migrate: ## migrations are embedded and run on service start; restarting applies new ones
	$(COMPOSE) restart auth event order payment notification analytics

replay-dlq: ## make replay-dlq QUEUE=notification.order_paid
	cd be && go run ./pkg/cmd/replay-dlq -queue $(QUEUE)

smoke: ## end-to-end contract check against the running gateway (expiry case needs ORDER_TTL=30s)
	cd fe && node scripts/smoke.mjs http://localhost:8080

loadtest: ## war tiket: 2,000 buyers vs 500 seats (k6 runs inside the compose network)
	docker run --rm --network tiketku_default -v "$(CURDIR)/loadtest/k6:/scripts" \
		-e BUYERS -e QUOTA \
		-e BASE_URL=http://gateway:8080/api grafana/k6:latest run /scripts/war.js

logs:
	$(COMPOSE) logs -f --tail 50
