# AGENTS.md — svc-feed

Сервис ленты и социальных взаимодействий. Детали API, лимитов, кеша и конфигурации — в [README.md](README.md).

## Границы ответственности

- Владеет: подписками, лентой, постами, лайками, комментариями (деревом), счётчиками и карточками пользователей в ленте.
- Не владеет: аккаунтами и сессиями (`svc-sso`), публичными данными профиля (`svc-profile`), файлами (`svc-media`).
- Зависимости: PostgreSQL `feed-db`, Redis `feed-redis` (кеш `login`/`nickname`/`avatar_url`), Kafka (consumer `profile-events`, группа `feed-profile-consumer-group`), gRPC-клиент `svc-profile`, HTTP-клиент `svc-media` (внутренний API по `MEDIA_INTERNAL_TOKEN`).
- В `svc-sso` напрямую не ходит; Kafka-producer не использует.

## Команды

Из `svc-feed/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...
go run ./cmd/migrate
go run ./cmd/server
```

Из корня: `make migrate-feed`, `make up`. Миграции встроены через `migrations/embed.go`.

## Архитектура

- `cmd/server`, `cmd/migrate` — точки входа.
- `internal/app` (`app.go`, `wiring.go`, `clients.go`) — composition root: PostgreSQL, Redis, gRPC/HTTP-клиенты, consumer `profile-events`, rate limiter, HTTP-сервер и graceful shutdown.
- `internal/api` — `router.go`; `handler/{feed,post,like,comment,subscription,profile}` и общие `handler/pagination.go`, `mappers.go`, `errors.go`, `request.go`, `validation.go`; `dto`; `middleware`; `limit/ratelimiter`; `requestinfo`.
- `internal/service` — `post`, `comment`, `like`, `subscription`, `profile` (карточки пользователей и счётчики), `login` (resolver), `cache` (Redis `user_info:<id>`), `eventbus` (consumer `profile-events`), `auth` (проверка JWT).
- `internal/repository` — PostgreSQL: `post`, `comment`, `like`, `subscription`.
- `internal/adapter` — `profile` (gRPC), `media` (HTTP).
- `internal/domain` — `model`, `errors`; `internal/observability` — `logger`, `audit`, `metrics`; `internal/buildinfo` — версия сборки из ldflags.
- `internal/gen/profile` — сгенерированный gRPC-код, руками не править.

Новый эндпоинт: handler в `internal/api/handler/<домен>`, маршрут в `router.go`, логика в `internal/service`, SQL в `internal/repository`. Миграции — новым файлом в `migrations/`.

## Ключевые инварианты

- Курсоры: `from` — UUIDv7, `count` по умолчанию 20, максимум 100; списки сортируются от новых к старым и возвращают `next_cursor`, который клиент передаёт обратно в `from`. Не меняй семантику курсоров без обновления клиентов (`frontend/`).
- Посты: текст до 5000 символов, до 10 фото (`photo_ids`); текст может быть пустым, если есть хотя бы одно фото. Фото сначала загружаются в `svc-media` (`POST /api/media/uploads?purpose=post`), затем привязываются через внутренний `attach`. Удалять пост может только автор; при удалении фото отвязываются (`detach`). В ответах ленты, поста и постов пользователя есть `photos` (`url`, `thumb_url`, размеры, позиция).
- Комментарии: до 2000 символов, опциональный `parent_comment_id`, ответы возвращаются вложенным деревом любой глубины.
- Профили: данные пользователей запрашиваются по gRPC у `svc-profile` и кешируются в Redis `user_info:<user_id>` на `LOGIN_CACHE_TTL` часов (по умолчанию 12). Consumer `profile-events` обновляет запись только если `revision` больше сохранённого (Lua-скрипт); отображаемое имя — `nickname` с fallback на `login`. В `svc-sso` напрямую не ходить.
- События `profile-events` доставляются at-least-once; контракт — [docs/profile-events.md](../docs/profile-events.md). Менять структуры событий можно только синхронно с `svc-profile` и другими потребителями.
- Rate limiting: per-user Redis token bucket после `Auth` (`middleware.LimitUser`), классы `read`/`write`/`content`, ключи `ratelimit:svc-feed:<scope>:<class>:<subject>` (см. [docs/rate-limiting.md](../docs/rate-limiting.md)). При ошибке Redis запрос пропускается (fail-open).
- Ошибки бизнес-логики преобразуются в HTTP-ответы через общий помощник `WriteError` (JSON-конверт), чтобы `error_kind` попадал в access-log. Успешные значимые действия — через `audit.Success`. См. [docs/logging.md](../docs/logging.md), [docs/metrics.md](../docs/metrics.md).

## Синхронизация с кодом

Источники истины: [README.md](README.md), [docs/profile-events.md](../docs/profile-events.md), `proto/profile.proto`, `docker-compose.yaml`, `kafka/topics.txt`. При изменении команд, структуры, контрактов или инвариантов обнови этот файл (и вынесенный `docs/*.md`, если раздел туда вынесен); общие правила — в [корневом AGENTS.md](../AGENTS.md).
