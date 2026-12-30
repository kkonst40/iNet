# AGENTS.md — svc-sso

Сервис учётных записей и аутентификации. Детали HTTP/gRPC API, схемы БД, ключей Redis и конфигурации — в [README.md](README.md).

## Границы ответственности

- Владеет: логином, хешем пароля, `login_version`, сессиями (Redis), outbox и событиями `user-events`.
- Не владеет: публичным профилем (никнейм, аватар, био, дата рождения — `svc-profile`).
- Зависимости: PostgreSQL `sso-db`, Redis `sso-redis` (сессии и rate limiting), Kafka (producer `user-events` через outbox-relay).
- Кто использует: `svc-profile` ходит по gRPC `UserService` и читает `user-events`; `svc-chat` и `svc-feed` напрямую в `svc-sso` не обращаются.

## Команды

Из `svc-sso/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...
go run ./cmd/migrate
go run ./cmd/server
```

Из корня: `make migrate-sso`, `make up`. Миграции встроены через `migrations/embed.go`.

## Архитектура

- `cmd/server`, `cmd/migrate` — точки входа.
- `internal/app/app.go` — composition root: подключения к PostgreSQL/Redis/Kafka, проводка, регистрация HTTP-маршрутов и gRPC-сервера, жизненный цикл и graceful shutdown.
- `internal/api` — `handler` (`user_http.go`, `user_grpc.go`), `dto`, `middleware` (auth, logger, recovery, metrics, timeout, gRPC-интерцептор), `requestinfo`.
- `internal/service` — бизнес-логика: `user`, `auth` (JWT, refresh-сессии), `credvalidator`, `pwdhasher`, `eventbus` (Kafka-producer), `outbox` (диспетчер).
- `internal/repo` — PostgreSQL (`user`, `outbox`, `db.go`) и Redis (`session`); SQL и Redis-команды только здесь.
- `internal/domain` — `model`, `errors`, `event`; `internal/observability` — `logger`, `audit`, `metrics`; `internal/buildinfo` — версия сборки из ldflags.
- `internal/gen/user` — сгенерированный gRPC-код из `proto/user.proto`, руками не править.

Новый HTTP-эндпоинт: метод в `internal/api/handler`, маршрут и middleware в `internal/app/app.go`, логика в `internal/service`, SQL в `internal/repo`. Для изменения gRPC-контракта обнови `proto/user.proto` и сгенерированный код в `internal/gen/user`, затем `handler/user_grpc.go` и регистрацию в `app.go`. Миграции — новым файлом в `migrations/`.

## Ключевые инварианты

- Сессии живут только в Redis. Хранится SHA-256 хеш refresh-токена (не сам токен). Ротация — атомарный Lua-скрипт: старый токен в grace-окне возвращает тот же новый токен, после окна считается кражей и отзывает все сессии пользователя. Не меняй формат ключей (`session:`, `refresh:`, `rotated:`, `grace:`, `user_sessions:`, `user_device:`) и логику ротации без миграции.
- JWT HS256 по общему контракту: `id`, `userName`, `sid`, `iss`, `aud`, `exp`. Refresh-токен — HttpOnly cookie `sso_refresh` с путём `/api/sso/`. Изменение claims или конфига затрагивает все сервисы.
- `login_version` растёт при каждой смене логина. Изменение пользователя и запись `LOGIN_UPDATE` в outbox выполняются в одной транзакции. Kafka-key — `user_<user_id>`, `payload` — вложенный JSON-объект (без двойного кодирования), доставка at-least-once. Контракт — [docs/user-events.md](../docs/user-events.md); менять его можно только вместе с потребителями (`svc-profile`) и документацией.
- Валидация: логин 5–20 символов `A-Za-z0-9_`; пароль 8–32 символа из разрешённого набора (настраивается `CRED_*`). Занятый логин — `409`, неверная пара логин/пароль — `401`, неверный текущий пароль — `403`.
- `DELETE /{id}` удаляет только самого себя и отзывает сессии. Событие удаления пользователя не публикуется — связанные данные в других сервисах автоматически не чистятся.
- Rate limiting: Redis token bucket (`internal/api/limit/ratelimiter`); `POST /login` — по IP (`auth_login_ip`) и паре `(IP, SHA-256 логина)` (`auth_login_key`, тело запроса читается и восстанавливается middleware), `/register` и `/refresh` — по IP, остальные ручки — per-user `read`/`write` после `Auth`. Ключи `ratelimit:svc-sso:*`; при ошибке Redis запрос пропускается (fail-open). См. [docs/rate-limiting.md](../docs/rate-limiting.md).
- Ошибки клиента в HTTP отдаются текстом (`http.Error`), а не JSON-конвертом, как в остальных сервисах.
- Наблюдаемость: `log/slog` с контекстом запроса, `audit.Success` после успешных действий, gRPC-интерцептор `GRPCUnaryLogger`. Логгер редактирует чувствительные поля, но логировать пароли, токены и логины в атрибутах всё равно нельзя. Правила — [docs/logging.md](../docs/logging.md), [docs/metrics.md](../docs/metrics.md).

## Синхронизация с кодом

Источники истины: [README.md](README.md), [docs/user-events.md](../docs/user-events.md), `proto/user.proto`, `docker-compose.yaml`, `kafka/topics.txt`. При изменении команд, структуры, контрактов или инвариантов обнови этот файл (и вынесенный `docs/*.md`, если раздел туда вынесен); общие правила — в [корневом AGENTS.md](../AGENTS.md).
