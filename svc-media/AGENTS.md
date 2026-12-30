# AGENTS.md — svc-media

Сервис хранения и обработки файлов: фотографии постов и вложения чата. Детали API, обработки изображений, бакетов и конфигурации — в [README.md](README.md).

## Границы ответственности

- Владеет: метаданными файлов (`media_assets`, `media_links`), обработкой изображений, привязками к постам и сообщениям, бакетами `media-public` и `media-private`, фоновой очисткой.
- Не владеет: фото профилей (бакет `profile-media` в `svc-profile`), аккаунтами и сессиями (JWT проверяется локально), бизнес-сущностями постов и чатов.
- Зависимости: PostgreSQL `media-db`, Redis `media-redis` (только rate limiting), MinIO/S3. Kafka не используется, события не публикуются.
- Кто использует: `svc-feed` и `svc-chat` вызывают внутренний API с заголовком `X-Internal-Token`; браузер загружает файлы в публичные ручки.

## Команды

Из `svc-media/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...
go run ./cmd/migrate
go run ./cmd/server
```

Из корня: `make migrate-media`, `make up`. Миграции встроены через `migrations/embed.go`.

## Архитектура

- `cmd/server`, `cmd/migrate` — точки входа.
- `internal/app` (`app.go` — composition root и `cleanupLoop`, `wiring.go`, `clients.go`) — подключения к PostgreSQL, Redis и S3, создание бакетов при старте, проводка, HTTP-сервер, фоновая очистка, graceful shutdown.
- `internal/api` — `router.go` (отдельные стеки для публичных и внутренних ручек); `handler/media` (загрузка/удаление), `handler/internalmedia` (`attach`, `link`, `detach`, `assets`, `content`); `dto`; `middleware` (включая `internal_auth.go`); `limit/ratelimiter`; `requestinfo`.
- `internal/service` — `media` (жизненный цикл файлов и очистка), `imaging` (декодирование, EXIF, ресайз, кодирование), `storage` (S3), `auth` (проверка JWT).
- `internal/repository/media` — PostgreSQL.
- `internal/domain` — `model`, `errors`; `internal/observability` — `logger`, `audit`, `metrics`; `internal/buildinfo` — версия сборки из ldflags.

Новый публичный эндпоинт: handler в `internal/api/handler/media`, маршрут в публичном стеке `router.go`, логика в `internal/service`, SQL в `internal/repository/media`. Внутренние ручки — только в `handler/internalmedia` и под `middleware.InternalAuth`. Миграции — новым файлом в `migrations/`.

## Ключевые инварианты

- Жизненный цикл: загрузка создаёт `media_assets` со статусом `pending` и TTL 24 ч (`MEDIA_PENDING_TTL_HOURS`); `attach` переводит в `attached` и очищает `expires_at`; `detach` удаляет ссылки и, если ссылок не осталось, переводит файл в `deleting`, удаляет объекты MinIO и строку БД. Фоновая очистка запускается раз в 60 мин (`MEDIA_CLEANUP_INTERVAL_MINUTES`), обрабатывает до 100 записей за проход, удаляет просроченные `pending` и завершает незавершённые `deleting`. Не ломай переходы статусов и идемпотентность очистки.
- Привязки: `media_links` (`resource_type`: `post` | `chat_message`, `resource_id`). Пост владеет фото один-к-одному; сообщения чата могут переиспользовать один файл через `link` (пересылка). `attach` проверяет владельца (`owner_id`), `link` владельца не проверяет — доступ к контенту контролируется членством в чате на стороне `svc-chat`.
- Публичные ручки: `POST /uploads?purpose=post|chat`, `DELETE /uploads/{mediaId}` (удаляет только свою загрузку в статусе `pending`). `multipart/form-data`, поле `file` (для совместимости принимается `photo`). Максимум 10 МБ (`MEDIA_MAX_UPLOAD_BYTES`). Для чата `url` и `thumb_url` пустые: публичного адреса у приватных файлов нет.
- Rate limiting: per-user Redis token bucket после `Auth` (`middleware.LimitUser`): `POST /uploads` — класс `heavy` (1 rps / burst 12), `DELETE /uploads/{mediaId}` — `write` (2 rps / burst 10); ключи `ratelimit:svc-media:<scope>:<class>:<subject>` (см. [docs/rate-limiting.md](../docs/rate-limiting.md)). При ошибке Redis запрос пропускается (fail-open).
- Внутренние ручки `/internal/media/*` требуют `X-Internal-Token` (`MEDIA_INTERNAL_TOKEN`) и доступны только внутри Docker-сети; nginx не должен пропускать `/api/media/internal/` наружу. Не добавляй внутренние ручки в публичный стек middleware.
- Обработка изображений: поддерживаются JPEG, PNG, WebP; для чата GIF и остальные форматы сохраняются как документы, посты принимают только изображения. EXIF-ориентация применяется автоматически; лимиты исходника — 8192 px по стороне и 25 млн пикселей (`MEDIA_MAX_SOURCE_*`); пост — полное до 2048 px и превью 640 px, чат — 1600/320 px; непрозрачные пережимаются в JPEG q85, прозрачные сохраняются в PNG. Документы чата не декодируются и не пережимаются, отдаются с `X-Content-Type-Options: nosniff` и `Content-Disposition: attachment`; `variant=thumb` для документа — `404`.
- Бакеты: `media-public` (фото постов, анонимное чтение включено, nginx отдаёт `/media/posts/`), `media-private` (вложения чата, публичной политики нет, контент отдаётся только через `svc-chat` `GET /api/chat/media/{mediaId}`). Сервис создаёт бакеты при старте и включает анонимное чтение для `media-public`. Ключи: `<owner_id>/<media_id>.<ext>` и `<owner_id>/<media_id>_thumb.<ext>`; уникальный ключ на загрузку позволяет кешировать файлы надолго.
- Наблюдаемость: `log/slog`, `audit.Success` для успешных действий (`media.uploaded`, `media.attached` и т.п.), ошибки бизнес-логики — через `WriteError` (JSON-конверт). См. [docs/logging.md](../docs/logging.md), [docs/metrics.md](../docs/metrics.md).

## Синхронизация с кодом

Источники истины: [README.md](README.md), `docker-compose.yaml`, `frontend/nginx.conf`, `prometheus/` (метрики и алерты). При изменении команд, структуры, контрактов или инвариантов обнови этот файл (и вынесенный `docs/*.md`, если раздел туда вынесен); общие правила — в [корневом AGENTS.md](../AGENTS.md).
