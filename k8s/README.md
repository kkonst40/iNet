# iNet в локальном Kubernetes

Манифесты для локального запуска всего стека iNet в Kubernetes: 5 Go-сервисов, React-клиент за nginx, пять PostgreSQL, пять Redis, Kafka (KRaft), MinIO и одноразовые Job-ы (`kafka-init` + миграции). Для локальной разработки без Kubernetes остаётся `docker-compose.yaml` / `make up`.

## Требования

- Docker Desktop (Windows/macOS) или Docker Engine;
- `kubectl` (Kustomize встроен, отдельный `kustomize` не нужен);
- локальный кластер: **Docker Desktop Kubernetes** или **kind**.

### Вариант 1: Docker Desktop Kubernetes

`Settings → Kubernetes → Enable Kubernetes → Apply & Restart`, затем убедиться, что активен контекст `docker-desktop`:

```bash
kubectl config use-context docker-desktop
kubectl get nodes
```

После этого:

```bash
make k8s-up
```

`make k8s-up` собирает локальные образы `inet/*:local`, создаёт Secret из `k8s/overlays/local/secrets.env` (если файла нет — копирует `secrets.env.example`), поднимает инфраструктуру, дожидается БД/Kafka, выполняет `kafka-init` и миграции, затем деплоит сервисы и nginx. Приложение: **http://localhost:30080** (если Docker Desktop не пробрасывает NodePort — `make k8s-port-forward` и **http://localhost:8080**). Prometheus из observability-overlay после `make k8s-observability-up` доступен на **http://localhost:30090** (fallback — `make k8s-prometheus-port-forward`).

### Вариант 2: kind (рекомендуется, если Docker Desktop Kubernetes не включён)

Нужен бинарник [kind](https://kind.sigs.k8s.io/). В Docker Desktop на WSL2 окружение может использовать cgroup v1, поэтому в Makefile закреплён образ узла `kindest/node:v1.32.0` (Kubernetes 1.37+ на cgroup v1 не стартует; при cgroup v2 можно переопределить `KIND_NODE_IMAGE`).

```bash
make k8s-kind-cluster     # kind create cluster --name inet --image kindest/node:v1.32.0 --config k8s/kind-config.yaml
make k8s-kind-up          # build + kind load docker-image + deploy
```

`k8s/kind-config.yaml` пробрасывает NodePort-ы `30080` (nginx) и `30090` (Prometheus) на хостовые `localhost:30080` и `localhost:30090`. Если kind-кластер был создан до появления порта `30090`, пересоздайте его (`make k8s-kind-down && make k8s-kind-cluster`) либо используйте `make k8s-prometheus-port-forward` (порт `30090` на хосте). Проверка: `kubectl config use-context kind-inet`, `make k8s-status`.

## Секреты

`k8s/overlays/local/secrets.env` не коммитится (в `.gitignore`). Шаблон: `k8s/overlays/local/secrets.env.example`. `make k8s-secrets` создаст файл из шаблона; для чего-то кроме локальной разработки замени значения. Формат — только строки `KEY=VALUE`, без inline-комментариев и кавычек. Kustomize генерирует из него Secret `inet-secrets-<hash>`; ссылки на Secret в Deployment/StatefulSet/Job обновляются автоматически.

## Команды

```bash
make k8s-build            # docker build образов inet/{sso,chat,feed,profile,media}:local и inet/frontend:local
make k8s-kind-cluster     # создать kind-кластер inet с портами 30080 и 30090
make k8s-kind-load        # загрузить локальные образы в kind
make k8s-up               # docker desktop k8s: build + staged deploy
make k8s-kind-up          # kind: build + load + staged deploy
make k8s-config           # namespace + ConfigMap/Secret
make k8s-infra            # PostgreSQL, Redis, Kafka, MinIO + ожидание rollout
make k8s-jobs             # пересоздать и дождаться kafka-init + 5 миграций
make k8s-apps             # приложения и nginx + ожидание rollout
make k8s-status           # pods, services, pvc, jobs
make k8s-logs             # логи всех pod-ов inet (tail 100)
make k8s-port-forward     # http://localhost:8080 -> svc/nginx:80
make k8s-validate         # отрендерить local/observability/loadtest и проверить манифесты client dry-run
make k8s-load-up          # observability + loadtest-лимиты svc-sso (K8s Prometheus :30090)
make k8s-load-restore     # вернуть штатные лимиты svc-sso
make k8s-down             # удалить namespace inet (PVC и данные тоже удаляются)
make k8s-kind-down        # удалить kind-кластер inet
```

Этапы (`k8s-config → k8s-infra → k8s-jobs → k8s-apps`) вызываются и по отдельности; `k8s-jobs` перед применением удаляет старые Job-ы, поэтому миграции и `kafka-init` выполняются заново при каждом деплое.

## Что создаётся

- **Namespace:** `inet`.
- **Инфраструктура:** 5 StatefulSet + PVC (`sso-db`, `chat-db`, `feed-db`, `profile-db`, `media-db`), 5 Deployment (`sso-redis`, …, `media-redis`), Kafka StatefulSet + PVC, MinIO StatefulSet + PVC.
- **Сервисы:** Deployment + Service для `sso-app` (8080, 50051, 9090), `chat-app` (8080, 9090), `feed-app` (8080, 9090), `profile-app` (8080, 50051, 9090), `media-app` (8080, 9090), `nginx` (80 → NodePort 30080).
- **Job-ы:** `kafka-init` (топики из `kafka/topics.txt`) и `sso-migrate`, `chat-migrate`, `feed-migrate`, `profile-migrate`, `media-migrate`.
- **DNS-имена** совпадают с `docker-compose.yaml`: `sso-db`, `sso-redis`, `kafka:29092`, `minio:9000`, `sso-app:50051`, `profile-app:50051`, `media-app:8080` и т.д. Поэтому конфиги сервисов и `prometheus/prometheus.yml` не меняются.

## Nginx в Kubernetes

`k8s/base/nginx/nginx.conf` — копия `frontend/nginx.conf`, но без Docker-resolver `127.0.0.11` и без `resolve` у upstream: в Kubernetes Service ClusterIP стабильны, и nginx резолвит `sso-app`, `chat-app`, `feed-app`, `profile-app`, `media-app`, `minio` через `/etc/resolv.conf` (CoreDNS) при старте. Конфиг кладётся в ConfigMap `nginx-config-<hash>`; при его изменении hash меняется, и Deployment `nginx` автоматически перезапускается.

## Наблюдаемость (опционально)

Поверх работающего core-стека можно включить Prometheus, Alertmanager и Grafana:

```bash
make k8s-observability-up      # применить k8s/overlays/observability и дождаться rollout
make k8s-grafana-port-forward  # http://localhost:3000 (логин/пароль: GRAFANA_ADMIN_USER / GRAFANA_ADMIN_PASSWORD)
make k8s-prometheus-port-forward    # fallback: http://localhost:30090 (обычно уже доступен через NodePort)
make k8s-alertmanager-port-forward  # http://localhost:9093
make k8s-observability-down    # удалить StatefulSet/Service/PVC/ConfigMap наблюдаемости
```

Overlay переиспользует `../local` (namespace, `inet-secrets`, сервисы) и добавляет StatefulSet + Service для `prometheus`, `alertmanager`, `grafana` с PVC. Конфиги и дашборды генерируются Kustomize из существующих файлов репозитория (`prometheus/prometheus.yml`, `prometheus/rules/*`, `alertmanager/*`, `grafana/provisioning/*`, `grafana/dashboards/*`) в ConfigMap-ы с hash-суффиксами. Prometheus скрейпит `sso-app:9090`, `chat-app:9090`, `feed-app:9090`, `profile-app:9090`, `media-app:9090`, принимает remote write k6 (`--web.enable-remote-write-receiver`) и опубликован через NodePort `30090`; Grafana провижинит datasource-ы `prometheus`/`alertmanager` и все 5 дашбордов; Alertmanager читает `TELEGRAM_BOT_TOKEN`/`TELEGRAM_CHAT_ID` из `inet-secrets` (локальные значения из `secrets.env` — заглушки, для реальных уведомлений замените их).

## Нагрузочное тестирование (k6)

Локальные load-тесты идут по этому K8s-стеку, Docker Compose для них не
используется:

```bash
make k8s-load-up        # observability + k8s/overlays/loadtest (IP-auth лимиты svc-sso)
./load/run.sh seed      # пул пользователей/постов/чатов; PowerShell: .\load\run.ps1 seed
./load/run.sh smoke     # быстрая проверка
./load/run.sh average   # средняя нагрузка + метрики в Prometheus K8s
./load/run.sh stress    # максимальная нагрузка + метрики в Prometheus K8s
make k8s-load-restore   # вернуть штатные лимиты sso-app
```

- k6 запускается на хосте: приложение — `http://localhost:30080`, Prometheus
  remote write — `http://localhost:30090/api/v1/write`.
- `k8s/overlays/loadtest` наследует observability-overlay и патчит только
  `Deployment/sso-app`: `RATE_LIMIT_AUTH_LOGIN_IP_*`,
  `RATE_LIMIT_AUTH_REGISTER_IP_*`, `RATE_LIMIT_AUTH_REFRESH_IP_*` →
  `60000`/мин, burst `2000`. Per-user лимиты, `auth_login_key` и
  `WSCONNS_PER_USER` остаются штатными; `make k8s-load-restore` возвращает
  обычный слой приложений.
- Данные seed/нагрузки живут в PVC namespace `inet`; чистый прогон —
  `make k8s-down`, затем заново `make k8s-kind-up` (или `make k8s-up`) и
  `make k8s-load-up`. Подробности и удалённые стенды — в
  [`load/README.md`](../load/README.md).

## Ограничения

- Один узел и один экземпляр каждого сервиса/БД/Kafka; это окружение для локальной разработки и проверки манифестов, не production.
- Секреты — локальные dev-значения из `secrets.env`; для реального кластера нужны внешние секреты и реестр образов.
- Нет Ingress/TLS: наружу опубликованы nginx NodePort `30080` и Prometheus NodePort `30090` (для k6 и UI); Grafana/Alertmanager доступны через `kubectl port-forward`.
- Данные PVC удаляются вместе с namespace (`make k8s-down`).
