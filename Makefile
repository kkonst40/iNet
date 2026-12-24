PROJECT_NAME ?= $(notdir $(CURDIR))
COMPOSE ?= docker compose --project-name $(PROJECT_NAME) -f docker-compose.yaml
COMPOSE_LOAD ?= $(COMPOSE) -f docker-compose.loadtest.yaml
PROJECT_LOAD ?= $(PROJECT_NAME)-load
COMPOSE_LOADSTACK ?= docker compose --project-name $(PROJECT_LOAD) -f docker-compose.yaml -f docker-compose.loadtest.yaml
PROMETHEUS_IMAGE ?= prom/prometheus:v3.5.0
ALERTMANAGER_IMAGE ?= prom/alertmanager:v0.35.1

up:
	$(COMPOSE) up -d --build
	$(COMPOSE) restart nginx

up-no-build:
	$(COMPOSE) up -d --no-build
	$(COMPOSE) restart nginx

# nginx читает bind-mount конфиг только при старте/reload.
# После правки frontend/nginx.conf: make reload-nginx.
reload-nginx:
	$(COMPOSE) exec -T nginx nginx -t
	$(COMPOSE) exec -T nginx nginx -s reload

# Проверки фронтенда в контейнере Node (на хосте Node.js не обязателен).
# В CI те же команды выполняются напрямую через setup-node.
frontend-check:
	docker run --rm -v "$(CURDIR)/frontend:/app" -w /app node:24-alpine sh -c "npm ci && npm run lint && npm run typecheck && npm run build"

down:
	$(COMPOSE) down

down-v:
	$(COMPOSE) down -v

# Нагрузочные прогоны k6 запускаются скриптами load/run.sh или load/run.ps1
# (см. load/README.md). load-up поднимает IP-зависимые auth-лимиты svc-sso в
# текущем локальном стеке; per-user лимиты остаются штатными. load-restore
# возвращает штатную конфигурацию.
load-up:
	$(COMPOSE_LOAD) up -d sso-app feed-app chat-app profile-app media-app
	$(COMPOSE_LOAD) restart nginx

load-restore:
	$(COMPOSE) up -d --no-build sso-app feed-app chat-app profile-app media-app
	$(COMPOSE) restart nginx

# Изолированный load-стек (рекомендуемый способ): отдельный compose-проект
# $(PROJECT_LOAD) со своими volumes (i-load_*). Данные локального стека (i_*)
# не затрагиваются: локальный стек останавливается через down без -v, чтобы
# освободить фиксированные container_name и порты 80/9090/3000.
load-stack-up:
	$(COMPOSE) down
	$(COMPOSE_LOADSTACK) up -d --build
	$(COMPOSE_LOADSTACK) restart nginx
	$(MAKE) load-stack-migrate

load-stack-migrate:
	$(COMPOSE_LOADSTACK) --profile migrate build sso-db-migrate chat-db-migrate feed-db-migrate profile-db-migrate media-db-migrate
	$(COMPOSE_LOADSTACK) --profile migrate run --rm sso-db-migrate
	$(COMPOSE_LOADSTACK) --profile migrate run --rm chat-db-migrate
	$(COMPOSE_LOADSTACK) --profile migrate run --rm feed-db-migrate
	$(COMPOSE_LOADSTACK) --profile migrate run --rm profile-db-migrate
	$(COMPOSE_LOADSTACK) --profile migrate run --rm media-db-migrate

load-stack-down:
	$(COMPOSE_LOADSTACK) down -v --remove-orphans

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
