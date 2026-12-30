# AGENTS.md — svc-profile

Сервис публичных профилей пользователей. Детали API, gRPC, событий, MinIO и конфигурации — в [README.md](README.md).

## Границы ответственности

- Владеет: публичным профилем (`login` — копия, `nickname`, `bio`, `birth_date`, фото и аватар, `revision`, `source_login_version`), бакетом `profile-media`, gRPC `ProfileService`, outbox и событиями `profile-events`.
- Не владеет: паролями, refresh-токенами и сессиями (`svc-sso`). Фото профиля не проходят через `svc-media`.
- Зависимости: PostgreSQL `profile-db`, Redis `profile-redis` (только rate limiting), Kafka (consumer `user-events`, группа `profile-consumer-group`; producer `profile-events` через outbox), MinIO (`profile-media`), gRPC-клиент `svc-sso`.
- Кто использует: `svc-chat` и `svc-feed` ходят по gRPC `ProfileService` и читают `profile-events`.

## Команды

Из `svc-profile/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...
go run ./cmd/migrate
go run ./cmd/server
go run ./cmd/backfill-avatars
```

Из корня: `make migrate-profile`, `make backfill-avatars`, `make up`. Миграции встроены через `migrations/embed.go`.

## Архитектура

- `cmd/server`, `cmd/migrate`, `cmd/backfill-avatars` — точки входа.
- `internal/app` (`app.go`, `wiring.go`, `clients.go`) — composition root: PostgreSQL, Redis, S3, gRPC-клиент `svc-sso`, HTTP- и gRPC-серверы, consumer `user-events`, producer/outbox `profile-events`, graceful shutdown.
- `internal/api` — `router.go`, `handler/profile` (HTTP и gRPC), `dto`, `middleware` (включая gRPC-интерцептор), `requestinfo`.
- `internal/service` — `profile`, `avatar` (генерация квадратного аватара), `storage` (S3), `auth` (JWT), `eventbus` (consumer `user-events` и producer `profile-events`), `outbox` (диспетчер).
- `internal/repo` — PostgreSQL (`profile.go`, `db.go`, `outbox/`).
- `internal/adapter/sso` — gRPC-клиент `svc-sso`.
- `internal/domain` — `model`, `errors`, `event`; `internal/observability` — `logger`, `audit`, `metrics`; `internal/buildinfo` — версия сборки из ldflags.
- `internal/gen/profile`, `internal/gen/user` — сгенерированный gRPC-код, руками не править.

Новый HTTP-эндпоинт: метод в `internal/api/handler/profile`, маршрут и стек в `internal/api/router.go`, логика в `internal/service`, SQL в `internal/repo`. Миграции — новым файлом в `migrations/`.

## Ключевые инварианты

- Ленивое создание: `GET /me` создаёт профиль из JWT (`id`, `userName`), `nickname` по умолчанию равен логину; `GET /profiles/...` и gRPC при отсутствии профиля разрешают логин через `svc-sso` и создают запись. Отдельного события `USER_CREATED` нет.
- `login` — денормализованная копия из `svc-sso`. `LOGIN_UPDATE` применяется только если `login_version > profiles.source_login_version`: повторная или переставленная доставка не должна откатывать логин.
- `PROFILE_UPDATED` пишется в `profile_outbox` в одной транзакции с изменением `profiles`; `revision` монотонно растёт в той же транзакции. Событие публикуется при смене логина, никнейма, загрузке или удалении фото; при изменении только `bio`/`birth_date` — не публикуется. Payload: `login`, `nickname`, `avatar_url`, `revision`; key `user_<user_id>`. Контракт — [docs/profile-events.md](../docs/profile-events.md); на `revision` завязаны кеши `svc-chat` и `svc-feed`.
- Фото: JPEG/PNG/WebP/GIF до 5 МиБ (`PHOTO_MAX_BYTES`). Аватар генерируется синхронно (center-crop в квадрат, JPEG для непрозрачных, PNG для прозрачных, GIF — первый кадр, анимированный WebP отклоняется); лимиты декодирования — `AVATAR_*`, при превышении или ошибке декодирования загрузка отклоняется. Ключи уникальны на каждую загрузку (`users/<user_id>/<uuid-v7>...`) для безопасного кеширования; старые объекты удаляются при замене/удалении.
- Бакет `profile-media` и политика анонимного чтения создаются сервисом при старте. `GET /profiles/{userId}/avatar` — публичный (без JWT), отдаёт `302` на `/media/<avatar_key>` с `Cache-Control: no-cache`, профиль не создаёт; для неизвестного пользователя или без фото — `404`.
- `GET /avatars?ids=...` — батч до 100 UUID: дубли схлопываются, порядок сохраняется, отсутствующие или без фото возвращаются с `avatar_url: null`.
- `PUT /me` полностью заменяет редактируемые поля; `bio` и `birth_date` очищаются пустой строкой или `null`. Ограничения — `NICKNAME_MAX_LENGTH` (64), `BIO_MAX_LENGTH` (500), дата рождения не в будущем и не раньше 1900 года.
- `cmd/backfill-avatars` идемпотентен: обрабатывает профили батчами, обновляет строку только если `photo_key` не изменился, ошибки по отдельным профилям логирует и продолжает обработку.
- Ограничение: удаление пользователя в `svc-sso` не публикует событие, поэтому профиль и фото автоматически не удаляются.
- Rate limiting: per-user Redis token bucket после `Auth` (`middleware.LimitUser`, классы `read`/`write`/`heavy`), публичный `GET /profiles/{id}/avatar` — по IP (`middleware.LimitIP`); ключи `ratelimit:svc-profile:<scope>:<class>:<subject>` (см. [docs/rate-limiting.md](../docs/rate-limiting.md)). gRPC-ручки не лимитируются.
- Наблюдаемость: `log/slog` + `audit.Success`; логгер `svc-profile` дополнительно редактирует никнеймы, bio, даты рождения, ключи и URL фото. gRPC-интерцептор `GRPCUnaryLogger`. См. [docs/logging.md](../docs/logging.md), [docs/metrics.md](../docs/metrics.md).

## Синхронизация с кодом

Источники истины: [README.md](README.md), [docs/user-events.md](../docs/user-events.md), [docs/profile-events.md](../docs/profile-events.md), `proto/profile.proto`, `proto/user.proto`, `docker-compose.yaml`. При изменении команд, структуры, контрактов или инвариантов обнови этот файл (и вынесенный `docs/*.md`, если раздел туда вынесен); общие правила — в [корневом AGENTS.md](../AGENTS.md).
