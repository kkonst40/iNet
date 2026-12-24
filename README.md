# iNet

iNet — социальная сеть с лентой постов, чатами, профилями пользователей и загрузкой медиа. Проект состоит из пяти Go-сервисов, веб-клиента и инфраструктуры, которые запускаются вместе через Docker Compose или локальный Kubernetes.

## Функционал

- **Аутентификация** (`svc-sso`) — регистрация, вход по логину и паролю, JWT-сессии с refresh-токенами.
- **Профили** (`svc-profile`) — никнейм, аватар, публичный профиль, подписки и подписчики.
- **Лента** (`svc-feed`) — посты с фотографиями, комментарии с ответами, лайки, подписки.
- **Чаты** (`svc-chat`) — личные и групповые чаты, текстовые сообщения, изображения и документы, пересылка сообщений, WebSocket-доставка в реальном времени.
- **Медиа** (`svc-media`) — загрузка изображений и вложений в S3-совместимое хранилище, привязка к постам и сообщениям.
- **Веб-клиент** (`frontend/`) — SPA на React + TypeScript (Vite): вход, регистрация, лента, чат, профили, подписки.

## Стек

- **Backend:** Go (HTTP REST и gRPC), `log/slog`
- **Мониторинг:** Prometheus (`client_golang`), Alertmanager (Telegram), Grafana
- **Базы данных:** PostgreSQL (отдельная БД у каждого сервиса)
- **Кэш и Pub/Sub:** Redis
- **События:** Apache Kafka
- **Хранилище файлов:** MinIO (S3 API)
- **Frontend и прокси:** nginx, React, TypeScript, Vite
- **Запуск и CI:** Docker Compose, Kubernetes (Kustomize), GitHub Actions

## Запуск

Перед запуском скопируйте шаблоны окружения в `.env`:

```bash
cp .env.example .env
for s in svc-sso svc-chat svc-feed svc-profile svc-media; do cp "$s/.env.example" "$s/.env"; done
```

### Локальный запуск

Docker Compose используется для локальной разработки и нагрузочных
прогонов; Kubernetes — для локального кластера и прод/препрода.

```bash
make up
# или
docker compose up -d --build
```

Локальный `docker-compose.yaml` публикует порты сервисов для прямой отладки, но только на
`127.0.0.1`: HTTP-порты приложений `8080`–`8084`, gRPC `50051`/`50052`,
PostgreSQL `5432`–`5436`, Redis `6379`–`6383`, Kafka `9092`, Kafka UI `9000`,
Prometheus `9090`, Alertmanager `9093`, Grafana `3000`, метрики сервисов
`9101`–`9105` и MinIO `9002` (API) / `9003` (консоль). `nginx` доступен на
порту `80` — после старта приложение открывается по адресу
**http://localhost** (и по LAN-IP компьютера с других устройств, если firewall
разрешает входящий TCP `80`). Внутри Docker-сети все HTTP-сервисы слушают
`8080`, а gRPC — `50051`. Образ `nginx` собирается из `frontend/` вместе с
React-клиентом, поэтому Node.js на хосте не требуется; после изменения
исходников фронтенда пересоберите образ (`make up`). Применить миграции БД
можно командой `make migrate`, остановить стек — `make down` (volumes
сохраняются) или `make down-v` (удалить и данные).

### Локальный Kubernetes

В `k8s/` лежат Kustomize-манифесты всего стека: 5 сервисов, nginx, пять
PostgreSQL, пять Redis, Kafka, MinIO и Job-ы `kafka-init`/миграций. Нужны
`kubectl` и локальный кластер: встроенный Kubernetes в Docker Desktop либо
`kind`. Приложение публикуется через NodePort **http://localhost:30080**
(или `make k8s-port-forward` → `http://localhost:8080`).

```bash
# Вариант 1: Docker Desktop Kubernetes включён (контекст docker-desktop)
make k8s-up

# Вариант 2: kind (создаёт кластер inet с пробросом порта 30080)
make k8s-kind-cluster
make k8s-kind-up

make k8s-status
make k8s-observability-up   # опционально: Prometheus, Alertmanager, Grafana (порт-форварды см. k8s/README.md)
make k8s-down          # удалить namespace inet вместе с PVC
make k8s-kind-down     # удалить kind-кластер
```

Секреты локального overlay лежат в `k8s/overlays/local/secrets.env`
(игнорируется git; шаблон — `secrets.env.example`, `make k8s-secrets`
создаёт файл при отсутствии). Подробности, состав манифестов и ограничения
— в [`k8s/README.md`](k8s/README.md).

### Нагрузочное тестирование

Для проверки поведения стека под типичной («обычная жизнь» пользователей) и
максимальной нагрузкой есть k6-сценарии в [`load/`](load/README.md) (нужен
[k6](https://k6.io/) v2.x, Node.js не требуется). Рекомендуемый способ —
изолированный load-стек в отдельном compose-проекте `i-load` со своими
volumes: после прогона он удаляется вместе с данными, не затрагивая локальный стек.

```bash
make load-stack-up      # остановить локальный стек (данные сохранятся), поднять i-load + миграции
./load/run.sh seed      # обязательно: у load-стека пустые БД; PowerShell: .\load\run.ps1 seed
./load/run.sh smoke     # быстрая проверка
./load/run.sh average   # средняя нагрузка
./load/run.sh stress    # максимальная нагрузка
make load-stack-down    # удалить load-стек вместе с volumes i-load_* (локальные данные целы)
make up                 # вернуть локальный стек с прежними данными
```

Прогоны k6 вынесены в два равнозначных скрипта: `load/run.sh` (bash) и
`load/run.ps1` (PowerShell). В примере выше используется `.sh`; в PowerShell
укажите `.\load\run.ps1` и те же действия (`seed`, `smoke`, `average`,
`stress`), например `.\load\run.ps1 average -BaseUrl http://host:port -NoMetrics`.

`average` и `stress` — независимые сценарии: каждый запускается отдельно,
пишет отчёт в `load/results/` и отправляет метрики в Prometheus (дашборд
`iNet Load Test (k6)` в Grafana, `http://localhost:3000`; отключается флагом
`--no-metrics` в bash или `-NoMetrics` в PowerShell). Если нужно прогнать
сценарии прямо на текущем локальном стеке (данные останутся в его volumes),
есть `make load-up` / `make load-restore`. Подробности, параметры удалённого
test-стенда и ограничения — в [`load/README.md`](load/README.md).

## Документация

- [`load/README.md`](load/README.md) — нагрузочное тестирование k6: сценарии, лимиты, отчёты и дашборд
- [`docs/logging.md`](docs/logging.md) — логирование, audit-события и трассировка запросов
- [`docs/metrics.md`](docs/metrics.md) — метрики Prometheus, `/metrics`, Prometheus, Grafana и алерты Alertmanager/Telegram
- [`docs/rate-limiting.md`](docs/rate-limiting.md) — rate limiting: per-user/IP-лимиты, классы маршрутов, Redis и план миграции
- [`docs/user-events.md`](docs/user-events.md) — события `svc-sso`
- [`docs/profile-events.md`](docs/profile-events.md) — события `svc-profile`
- README сервисов: [`svc-sso`](svc-sso/README.md), [`svc-chat`](svc-chat/README.md), [`svc-feed`](svc-feed/README.md), [`svc-profile`](svc-profile/README.md), [`svc-media`](svc-media/README.md)
- [`frontend/README.md`](frontend/README.md) — React + TypeScript клиент: команды, маршруты, сборка и nginx
- [`k8s/README.md`](k8s/README.md) — локальный Kubernetes: kind/Docker Desktop, манифесты, команды и ограничения
