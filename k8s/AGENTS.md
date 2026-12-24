# AGENTS.md — k8s

Локальный Kubernetes-деплой iNet на Kustomize: `k8s/base` + `k8s/overlays/local`. Docker Compose остаётся для разработки без Kubernetes.

## Границы ответственности

- Владеет: манифестами Kubernetes для локального стека (инфраструктура, сервисы, nginx, Job-ы миграций/топиков, опциональная наблюдаемость), Kustomize-overlay, `kind-config.yaml`.
- Не владеет: бизнес-логикой сервисов и frontend; контракты — в `svc-*`, `frontend/`, `docs/`. Секреты локального overlay (`k8s/overlays/local/secrets.env`) не коммитятся.
- DNS-имена Kubernetes Service должны совпадать с именами из `docker-compose.yaml` (`sso-db`, `sso-redis`, `kafka`, `minio`, `sso-app`, `media-app`, …): на них завязаны ConfigMap-ы сервисов, `k8s/base/nginx/nginx.conf` и `prometheus/prometheus.yml`. Меняешь имя/порт — обновляй все три места и документацию.

## Команды

Из корня:

```bash
make k8s-kind-cluster   # kind-кластер inet (kindest/node:v1.32.0 для cgroup v1)
make k8s-kind-up        # build + kind load + staged deploy
make k8s-up             # Docker Desktop Kubernetes (локальные образы) 
make k8s-build / k8s-kind-load
make k8s-config / k8s-infra / k8s-jobs / k8s-apps
make k8s-status / k8s-logs / k8s-port-forward / k8s-validate
make k8s-observability-up / k8s-observability-down
make k8s-grafana-port-forward / k8s-prometheus-port-forward / k8s-alertmanager-port-forward
make k8s-down / k8s-kind-down
```

Приложение: `http://localhost:30080` (NodePort) или `http://localhost:8080` после `make k8s-port-forward`.

## Архитектура и инварианты

- **Kustomize без отдельного бинарника:** `kubectl kustomize --load-restrictor LoadRestrictionsNone k8s/overlays/local`. Флаг обязателен: `configMapGenerator kafka-init-files` в `k8s/base/kustomization.yaml` читает `kafka/init-topics.sh` и `kafka/topics.txt` за пределами `k8s/base`.
- **Слои по метке `inet/layer`:** `config` (Namespace/ConfigMap/Secret), `infra` (PostgreSQL, Redis, Kafka, MinIO), `jobs` (`kafka-init` + 5 миграций), `apps` (5 сервисов + nginx). Make применяет слои по очереди и ждёт rollout/complete; `k8s-jobs` пересоздаёт Job-ы, чтобы миграции выполнялись при каждом деплое.
- **Секреты:** `k8s/overlays/local/secrets.env.example` — шаблон; `secrets.env` генерируется Make при отсутствии и игнорируется git. `secretGenerator` создаёт `inet-secrets-<hash>`, Kustomize переписывает `secretRef` в base-манифестах. Не хардкодь hash вручную.
- **Env:** общие несекретные значения (`JWT_ISSUER`, `JWT_AUDIENCE`, TTL, cookie) — `inet-shared-config`; несекретные настройки сервисов — `<svc>-config`; креды и токены — `inet-secrets`. Каждый сервис получает `envFrom: <svc>-config, inet-shared-config, inet-secrets` (порядок как `env_file: [svc/.env, .env]` в Compose).
- **Nginx:** `k8s/base/nginx/nginx.conf` — отдельная K8s-версия `frontend/nginx.conf`: без `resolver 127.0.0.11` и без `resolve` у upstream (статический резолв через CoreDNS при старте). ConfigMap генерируется Kustomize с hash-суффиксом, поэтому изменение конфига перезапускает Deployment `nginx`. Обновляешь `frontend/nginx.conf` — синхронизируй K8s-вариант.
- **PVC:** `volumeClaimTemplates` без `storageClassName` (default StorageClass кластера; kind — `standard`, Docker Desktop — `hostpath`). `make k8s-down` удаляет namespace вместе с данными.
- **Образы:** `inet/{sso,chat,feed,profile,media,frontend}:local`, `imagePullPolicy: IfNotPresent`. kind требует `make k8s-kind-load`; Docker Desktop Kubernetes обычно видит локальные образы напрямую (если нет — используй kind). `kindest/node:v1.32.0` закреплён из-за cgroup v1 в Docker Desktop/WSL2 (1.37+ не стартует); при cgroup v2 можно переопределить `KIND_NODE_IMAGE`.
- **Probes:** TCP-пробы на HTTP-порт (отдельных `/healthz` в сервисах пока нет). Job-ы ждут БД/Kafka через initContainer-ы и `backoffLimit`.
- **Наблюдаемость:** опциональный overlay `k8s/overlays/observability` (`make k8s-observability-up`) переиспользует `../local` и добавляет StatefulSet-ы `prometheus`, `alertmanager`, `grafana` с PVC; ConfigMap-ы генерируются из `prometheus/`, `alertmanager/`, `grafana/` (load restrictor none). Service-имена `prometheus:9090`, `alertmanager:9093`, `grafana:3000` совпадают с provisioning-конфигами; Prometheus скрейпит `<svc>-app:9090`. Дашборды и правила меняются в исходных каталогах; после `make k8s-observability-up` hash ConfigMap меняется и pod перезапускается.

При изменении команд, портов, сервисов или состава стека обновляй этот файл, [README.md](README.md), корневой [AGENTS.md](../AGENTS.md) и [README.md](../README.md).
