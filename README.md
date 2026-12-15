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

Запуск всего стека:

```bash
docker compose up -d --build
```

После старта приложение доступно по адресу **http://localhost** (nginx, порт 80). Применить миграции БД можно командой `make migrate`, остановить стек — `docker compose down`.

## Документация

- [`docs/logging.md`](docs/logging.md) — логирование, audit-события и трассировка запросов
- [`docs/user-events.md`](docs/user-events.md) — события `svc-sso`
- [`docs/profile-events.md`](docs/profile-events.md) — события `svc-profile`
- README сервисов: [`svc-sso`](svc-sso/README.md), [`svc-chat`](svc-chat/README.md), [`svc-feed`](svc-feed/README.md), [`svc-profile`](svc-profile/README.md), [`svc-media`](svc-media/README.md)
