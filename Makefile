PROJECT_NAME ?= $(notdir $(CURDIR))
COMPOSE ?= docker compose --project-name $(PROJECT_NAME)
COMPOSE_DEV ?= $(COMPOSE) -f docker-compose.dev.yaml
GOPROXY ?= https://proxy.golang.org,direct
PROMETHEUS_IMAGE ?= prom/prometheus:v3.5.0
ALERTMANAGER_IMAGE ?= prom/alertmanager:v0.35.1

up:
	$(COMPOSE) up -d --build
	$(COMPOSE) restart nginx

up-dev:
	$(COMPOSE_DEV) up -d --build
	$(COMPOSE_DEV) restart nginx

up-no-build:
	$(COMPOSE) up -d --no-build
	$(COMPOSE) restart nginx

build:
	$(COMPOSE) build --build-arg GOPROXY=$(GOPROXY)

build-migrate:
	$(COMPOSE) --profile migrate build --build-arg GOPROXY=$(GOPROXY)

# nginx читает bind-mount конфиг только при старте/reload.
reload-nginx:
	$(COMPOSE) exec -T nginx nginx -t
	$(COMPOSE) exec -T nginx nginx -s reload

down:
	$(COMPOSE) down

down-dev:
	$(COMPOSE_DEV) down

down-v:
	$(COMPOSE) down -v

down-dev-v:
	$(COMPOSE_DEV) down -v

migrate-sso:
	$(COMPOSE) --profile migrate build sso-db-migrate
	$(COMPOSE) --profile migrate run --rm sso-db-migrate

migrate-chat:
	$(COMPOSE) --profile migrate build chat-db-migrate
	$(COMPOSE) --profile migrate run --rm chat-db-migrate

migrate-feed:
	$(COMPOSE) --profile migrate build feed-db-migrate
	$(COMPOSE) --profile migrate run --rm feed-db-migrate

migrate-profile:
	$(COMPOSE) --profile migrate build profile-db-migrate
	$(COMPOSE) --profile migrate run --rm profile-db-migrate

migrate-media:
	$(COMPOSE) --profile migrate build media-db-migrate
	$(COMPOSE) --profile migrate run --rm media-db-migrate

backfill-avatars:
	$(COMPOSE) run --rm profile-app ./backfill-avatars

migrate: migrate-sso migrate-chat migrate-feed migrate-profile migrate-media

test-integration:
	cd svc-sso && go test -tags=integration -count=1 ./internal/integration
	cd svc-chat && go test -tags=integration -count=1 ./internal/integration
	cd svc-feed && go test -tags=integration -count=1 ./internal/integration
	cd svc-profile && go test -tags=integration -count=1 ./internal/integration
	cd svc-media && go test -tags=integration -count=1 ./internal/integration

lint:
	cd svc-sso && golangci-lint run
	cd svc-chat && golangci-lint run
	cd svc-feed && golangci-lint run
	cd svc-profile && golangci-lint run
	cd svc-media && golangci-lint run

check-alerts:
	docker run --rm -v "$(CURDIR)/prometheus:/etc/prometheus:ro" --entrypoint promtool $(PROMETHEUS_IMAGE) check config /etc/prometheus/prometheus.yml
	docker run --rm -v "$(CURDIR)/prometheus:/etc/prometheus:ro" --workdir /etc/prometheus/tests --entrypoint promtool $(PROMETHEUS_IMAGE) test rules platform_test.yml dependencies_test.yml services_test.yml
	docker run --rm -v "$(CURDIR)/alertmanager/alertmanager.yml:/etc/alertmanager/alertmanager.yml:ro" -v "$(CURDIR)/alertmanager/templates:/etc/alertmanager/templates:ro" --entrypoint amtool $(ALERTMANAGER_IMAGE) check-config /etc/alertmanager/alertmanager.yml
