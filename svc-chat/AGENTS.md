# AGENTS.md — svc-chat

Сервис чатов и доставки сообщений в реальном времени. Детали API, ролей, WebSocket, вложений и конфигурации — в [README.md](README.md).

## Границы ответственности

- Владеет: личными и групповыми чатами, участниками и ролями, сообщениями (ответы, пересылка), привязкой вложений к сообщениям, WebSocket-доставкой.
- Не владеет: пользователями и профилями (`svc-profile`), файлами (`svc-media`), аккаунтами (`svc-sso`).
- Зависимости: PostgreSQL `chat-db`; Redis `chat-redis` (кеш `user_info:<id>`, одноразовые WS-тикеты, Pub/Sub `chat:ws:events`); Kafka (consumer `profile-events`, группа `chat-profile-consumer-group`); gRPC-клиент `svc-profile`; HTTP-клиент `svc-media` (`MEDIA_URL`, `MEDIA_INTERNAL_TOKEN`, `MEDIA_TIMEOUT`).
- В `svc-sso` напрямую не ходит и `user-events` не читает. Kafka-producer не использует.

## Команды

Из `svc-chat/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...
go run ./cmd/migrate
go run ./cmd/server
```

Из корня: `make migrate-chat`, `make up`. Миграции встроены через `migrations/embed.go`.

## Архитектура

- `cmd/server`, `cmd/migrate` — точки входа.
- `internal/app` (`app.go`, `wiring.go`, `clients.go`) — composition root: PostgreSQL, Redis, gRPC/HTTP-клиенты, consumer `profile-events`, `hub` и `wsbus`, rate limiter, HTTP-сервер, graceful shutdown.
- `internal/api` — `router.go` (отдельные стеки middleware для HTTP и WebSocket); `handler/{chat,chatuser,message,media,wsticket,ws}`; `dto`; `middleware` (включая `TicketAuth`); `limit/{ratelimiter,conntracker}`; `requestinfo`.
- `internal/hub` — WebSocket-соединения и доставка локальным клиентам; `internal/wsbus` — Pub/Sub-шина между репликами через Redis.
- `internal/service` — `chat`, `chatuser`, `message`, `chatmedia` (доступ к вложениям), `auth` (JWT и WS-тикеты), `cache`, `dispatcher` (рассылка событий участникам чата), `eventbus` (consumer `profile-events`).
- `internal/repository` — PostgreSQL: `chat`, `chatuser`, `message`.
- `internal/adapter` — `profile` (gRPC), `media` (HTTP).
- `internal/domain` — `model`, `errors`, `event`; `internal/observability` — `logger`, `audit`, `metrics`; `internal/buildinfo` — версия сборки из ldflags.
- `internal/gen/profile` — сгенерированный gRPC-код, руками не править; `internal/testutil` — фейки, фикстуры и хелперы для тестов.

Новый HTTP-эндпоинт: handler в `internal/api/handler/<домен>`, маршрут и стек в `router.go`, логика в `internal/service`, SQL в `internal/repository`. Новое WS-событие: структура в `internal/domain/event`, публикация через `dispatcher` (доставка участникам чата через `hub`/`wsbus`). Миграции — новым файлом в `migrations/`.

## Ключевые инварианты

- Роли: `common < admin < owner`. `owner` удаляет чат и управляет владельцами; `admin` переименовывает чат и управляет участниками; нельзя удалить последнего владельца. Проверки ролей — на сервере, не полагайся на клиент.
- Сообщение: текст до 4096 символов, вложений до 5; текст и вложения могут быть пустыми по отдельности, но не оба сразу. `PUT /messages/{msgId}` — редактирование своего непересланного сообщения; `DELETE` — своего, а модератор с более высокой ролью может удалить чужое. Пересылка (`POST /chats/{chatId}/messages/forward`) сохраняет автора, текст и вложения.
- История сообщений: от новых к старым, `count` по умолчанию 20, максимум 100, курсор `from` — UUIDv7.
- Вложения: браузер загружает файл в `svc-media` (`purpose=chat`), `svc-chat` передаёт только `media_id`. `GET /media/{mediaId}` проверяет членство в чате, которому принадлежит сообщение; посторонний получает `404`. У вложений чата нет публичного URL, документы отдаются только как `Content-Disposition: attachment`. При пересылке используется `link` без проверки владельца (доступ ограничен участниками целевого чата). При удалении сообщения или чата вложения отвязываются (`detach`).
- Rate limiting: per-user Redis token bucket после `Auth`/`TicketAuth` (`middleware.LimitUser`), классы `read`/`write`/`content`/`heavy`; ключи `ratelimit:svc-chat:<scope>:<class>:<subject>` (см. [docs/rate-limiting.md](../docs/rate-limiting.md)). При ошибке Redis запрос пропускается (fail-open).
- WebSocket: браузер не передаёт `Authorization` в handshake, поэтому flow двухшаговый: `POST /ws-ticket` (JWT) → одноразовый тикет TTL 30 с (`WS_TICKET_TTL_SECONDS`) → `GET /connect?ticket=...` (nginx проксирует `/ws?ticket=...` сюда). Тикет одноразовый; лимит одновременных соединений пользователя — `WSCONNS_PER_USER` (по умолчанию 10, `conntracker` in-memory на реплику; глобальный Redis-реестр — при масштабировании).
- Доставка между репликами: события публикуются в Redis Pub/Sub `chat:ws:events` (`WS_EVENT_CHANNEL`), каждая реплика подписана и отдаёт события только своим соединениям — sticky sessions не нужны. Pub/Sub at-most-once: ошибка публикации логируется, но HTTP-запрос не падает (сообщение уже в PostgreSQL). Не заменяй доставку на локальную в рамках одного процесса.
- Создание чатов: `POST /chats/personal` `{ "user_name": "..." }` — личный чат с пользователем; `POST /chats/group` `{ "name": "...", "user_names": [...] }` — создатель становится `owner`.
- Кеш профилей: `user_info:<user_id>` в Redis с TTL `LOGIN_CACHE_TTL` ч (по умолчанию 12); `profile-events` обновляет запись только при большем `revision`; отображаемое имя — `nickname` с fallback на `login`. Не ходить в `svc-sso`.
- Наблюдаемость: `log/slog`, `audit.Success`, метрики `chat_ws_*` для WebSocket-соединений (`GET /connect` не входит в HTTP-метрики). Ошибки бизнес-логики отдаются через `WriteError` (JSON-конверт). См. [docs/logging.md](../docs/logging.md), [docs/metrics.md](../docs/metrics.md).

## Синхронизация с кодом

Источники истины: [README.md](README.md), [docs/profile-events.md](../docs/profile-events.md), `proto/profile.proto`, `docker-compose.yaml`, `frontend/nginx.conf`, `kafka/topics.txt`. При изменении команд, структуры, контрактов или инвариантов обнови этот файл (и вынесенный `docs/*.md`, если раздел туда вынесен); общие правила — в [корневом AGENTS.md](../AGENTS.md).
