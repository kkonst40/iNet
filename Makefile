PROJECT_NAME ?= $(notdir $(CURDIR))
COMPOSE ?= docker compose --project-name $(PROJECT_NAME) -f docker-compose.yaml
COMPOSE_LOAD ?= $(COMPOSE) -f docker-compose.loadtest.yaml
PROJECT_LOAD ?= $(PROJECT_NAME)-load
COMPOSE_LOADSTACK ?= docker compose --project-name $(PROJECT_LOAD) -f docker-compose.yaml -f docker-compose.loadtest.yaml
PROMETHEUS_IMAGE ?= prom/prometheus:v3.5.0
ALERTMANAGER_IMAGE ?= prom/alertmanager:v0.35.1

# Local Kubernetes (Kustomize) settings.
KUBECTL ?= kubectl
K8S_NAMESPACE ?= inet
K8S_LOCAL_OVERLAY ?= k8s/overlays/local
K8S_KUSTOMIZE ?= $(KUBECTL) kustomize --load-restrictor LoadRestrictionsNone $(K8S_LOCAL_OVERLAY)
K8S_IMAGES ?= inet/sso:local inet/chat:local inet/feed:local inet/profile:local inet/media:local inet/frontend:local
K8S_OBSERVABILITY_OVERLAY ?= k8s/overlays/observability
K8S_OBSERVABILITY_KUSTOMIZE ?= $(KUBECTL) kustomize --load-restrictor LoadRestrictionsNone $(K8S_OBSERVABILITY_OVERLAY)
KIND ?= kind
KIND_CLUSTER ?= inet
KIND_NODE_IMAGE ?= kindest/node:v1.32.0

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

check-agents:
	bash scripts/check-agents.sh

# ---------- Local Kubernetes ----------
# Full local stack in Kubernetes using k8s/base + k8s/overlays/local.
# Requirements: kubectl and a local cluster (Docker Desktop Kubernetes or kind).
# On kind, create the cluster first and load local images:
#   make k8s-kind-cluster
#   make k8s-kind-up
# On Docker Desktop Kubernetes local images are picked up directly:
#   make k8s-up
# App URL: http://localhost:30080 (or: make k8s-port-forward -> http://localhost:8080).

k8s-secrets:
	$(if $(wildcard k8s/overlays/local/secrets.env),,$(file >k8s/overlays/local/secrets.env,$(file <k8s/overlays/local/secrets.env.example)))

k8s-build:
	docker build -t inet/sso:local ./svc-sso
	docker build -t inet/chat:local ./svc-chat
	docker build -t inet/feed:local ./svc-feed
	docker build -t inet/profile:local ./svc-profile
	docker build -t inet/media:local ./svc-media
	docker build -t inet/frontend:local ./frontend

k8s-kind-cluster:
	$(KIND) create cluster --name $(KIND_CLUSTER) --image $(KIND_NODE_IMAGE) --config k8s/kind-config.yaml

k8s-kind-load:
	$(KIND) load docker-image --name $(KIND_CLUSTER) $(K8S_IMAGES)

k8s-config: k8s-secrets
	$(KUBECTL) apply -f k8s/base/namespace.yaml
	$(K8S_KUSTOMIZE) | $(KUBECTL) apply -f - -l inet/layer=config

k8s-infra: k8s-config
	$(K8S_KUSTOMIZE) | $(KUBECTL) apply -f - -l inet/layer=infra
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/sso-db --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/chat-db --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/feed-db --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/profile-db --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/media-db --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/sso-redis --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/chat-redis --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/feed-redis --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/profile-redis --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/media-redis --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/kafka --timeout=240s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/minio --timeout=180s

k8s-jobs: k8s-infra
	$(KUBECTL) -n $(K8S_NAMESPACE) delete job -l inet/layer=jobs --ignore-not-found
	$(K8S_KUSTOMIZE) | $(KUBECTL) apply -f - -l inet/layer=jobs
	$(KUBECTL) -n $(K8S_NAMESPACE) wait --for=condition=complete job -l inet/layer=jobs --timeout=300s

k8s-apps: k8s-jobs
	$(K8S_KUSTOMIZE) | $(KUBECTL) apply -f - -l inet/layer=apps
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/sso-app --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/profile-app --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/media-app --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/feed-app --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/chat-app --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status deployment/nginx --timeout=180s

k8s-up: k8s-build k8s-apps

k8s-kind-up: k8s-build k8s-kind-load k8s-apps

k8s-down:
	$(KUBECTL) delete namespace $(K8S_NAMESPACE) --ignore-not-found --wait=true

k8s-kind-down:
	$(KIND) delete cluster --name $(KIND_CLUSTER)

k8s-status:
	$(KUBECTL) -n $(K8S_NAMESPACE) get pods,svc,pvc,jobs -o wide

k8s-logs:
	$(KUBECTL) -n $(K8S_NAMESPACE) logs -l app.kubernetes.io/part-of=inet --all-containers --tail=100 --prefix --max-log-requests=30

k8s-port-forward:
	$(KUBECTL) -n $(K8S_NAMESPACE) port-forward svc/nginx 8080:80

# Optional observability overlay: Prometheus, Alertmanager, Grafana.
# Apply on top of a running core stack (k8s-up / k8s-kind-up).
k8s-observability-up: k8s-secrets
	$(K8S_OBSERVABILITY_KUSTOMIZE) | $(KUBECTL) apply -f - -l inet/layer=observability
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/prometheus --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/alertmanager --timeout=180s
	$(KUBECTL) -n $(K8S_NAMESPACE) rollout status statefulset/grafana --timeout=180s

k8s-observability-down:
	$(KUBECTL) -n $(K8S_NAMESPACE) delete statefulset,service,pvc -l inet/layer=observability --ignore-not-found
	$(KUBECTL) -n $(K8S_NAMESPACE) delete configmap -l inet/layer=observability --ignore-not-found

k8s-grafana-port-forward:
	$(KUBECTL) -n $(K8S_NAMESPACE) port-forward svc/grafana 3000:3000

k8s-prometheus-port-forward:
	$(KUBECTL) -n $(K8S_NAMESPACE) port-forward svc/prometheus 9090:9090

k8s-alertmanager-port-forward:
	$(KUBECTL) -n $(K8S_NAMESPACE) port-forward svc/alertmanager 9093:9093

k8s-validate: k8s-secrets
	$(K8S_KUSTOMIZE) | $(KUBECTL) apply --dry-run=client -f -
	$(K8S_OBSERVABILITY_KUSTOMIZE) | $(KUBECTL) apply --dry-run=client -f -
