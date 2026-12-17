# iNet

iNet — социальная сеть с лентой постов, чатами, профилями пользователей и загрузкой медиа. Проект состоит из пяти Go-сервисов, веб-клиента и инфраструктуры, которые запускаются вместе через Docker Compose.

## Функционал

- **Аутентификация** (`svc-sso`) — регистрация, вход по логину и паролю, JWT-сессии с refresh-токенами.
- **Профили** (`svc-profile`) — никнейм, аватар, публичный профиль, подписки и подписчики.
- **Лента** (`svc-feed`) — посты с фотографиями, комментарии с ответами, лайки, подписки.
- **Чаты** (`svc-chat`) — личные и групповые чаты, текстовые сообщения, изображения и документы, пересылка сообщений, WebSocket-доставка в реальном времени.
- **Медиа** (`svc-media`) — загрузка изображений и вложений в S3-совместимое хранилище, привязка к постам и сообщениям.
- **Веб-клиент** (`pages/`) — HTML/JS-интерфейс: вход, регистрация, лента, чат, профили, подписки.

## Стек

- **Backend:** Go (HTTP REST и gRPC), `log/slog`
- **Мониторинг:** Prometheus (`client_golang`), Alertmanager (Telegram), Grafana
- **Базы данных:** PostgreSQL (отдельная БД у каждого сервиса)
- **Кэш и Pub/Sub:** Redis
- **События:** Apache Kafka
- **Хранилище файлов:** MinIO (S3 API)
- **Frontend и прокси:** nginx, HTML/JavaScript
- **Запуск и CI:** Docker Compose, GitHub Actions

## Запуск

Перед запуском скопируйте шаблоны окружения в `.env`:

```bash
cp .env.example .env
for s in svc-sso svc-chat svc-feed svc-profile svc-media; do cp "$s/.env.example" "$s/.env"; done
```

### Обычный запуск

```bash
make up
# или
docker compose up -d --build
```

`docker-compose.yaml` — самостоятельный compose для обычного запуска: наружу
публикуется только `nginx` (порт `80`). Остальные сервисы, PostgreSQL, Redis,
Kafka и MinIO доступны только внутри Docker-сети. После старта приложение
доступно по адресу **http://localhost** (и по LAN-IP компьютера с других
устройств, если firewall разрешает входящий TCP `80`). Prometheus,
Alertmanager и Grafana работают внутри Docker-сети без публикации портов
наружу. Применить миграции БД можно командой `make migrate`, остановить стек —
`make down` или `docker compose down`.

### Запуск для локальной разработки

```bash
make up-dev
# или
docker compose -f docker-compose.dev.yaml up -d --build
```

`docker-compose.dev.yaml` — самостоятельный файл, его не нужно объединять с
основным. Он публикует порты сервисов для прямой отладки, но только на
`127.0.0.1`: HTTP-порты приложений `8080`–`8084`, gRPC `50051`/`50052`,
PostgreSQL `5432`–`5436`, Redis `6379`–`6381`, Kafka `9092`, Kafka UI `9000`,
Prometheus `9090`, Alertmanager `9093`, Grafana `3000`, метрики сервисов
`9101`–`9105` и MinIO `9002` (API) / `9003` (консоль). `nginx` по-прежнему
доступен на порту `80`. Внутри Docker-сети все HTTP-сервисы слушают `8080`,
а gRPC — `50051`; внешние порты для отладки остаются прежними.

## Документация

- [`docs/logging.md`](docs/logging.md) — логирование, audit-события и трассировка запросов
- [`docs/metrics.md`](docs/metrics.md) — метрики Prometheus, `/metrics`, Prometheus, Grafana и алерты Alertmanager/Telegram
- [`docs/user-events.md`](docs/user-events.md) — события `svc-sso`
- [`docs/profile-events.md`](docs/profile-events.md) — события `svc-profile`
- README сервисов: [`svc-sso`](svc-sso/README.md), [`svc-chat`](svc-chat/README.md), [`svc-feed`](svc-feed/README.md), [`svc-profile`](svc-profile/README.md), [`svc-media`](svc-media/README.md)
