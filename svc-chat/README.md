# svc-chat

Сервис чатов приложения [iChat](https://github.com/kkonst40/iChat): личные и
групповые чаты, сообщения, ответы, пересылка, вложения и WebSocket-доставка
в реальном времени.

## Что делает сервис

- создаёт личные и групповые чаты;
- ведёт участников и роли (`common`, `admin`, `owner`);
- хранит сообщения, ответы на сообщения и пересланные сообщения;
- принимает изображения и документы через `svc-media`;
- проверяет доступ к вложениям по членству в чате;
- отдаёт историю сообщений и список чатов;
- рассылает события чатов и сообщений подключённым клиентам по WebSocket;
- кеширует публичные имена и аватары пользователей в Redis;
- получает обновления профилей из Kafka-топика `profile-events`.

## Стек

- Go 1.27;
- PostgreSQL 17 (`chat-db`);
- Redis 8 (`chat-redis`) — кеш `login`, `nickname`, `avatar_url`,
  одноразовые WebSocket-тикеты и Pub/Sub для событий WebSocket между
  репликами;
- Kafka — консьюмер `profile-events` с группой
  `chat-profile-consumer-group`;
- gRPC-клиент `svc-profile` для получения логинов, никнеймов и аватаров;
- HTTP-клиент `svc-media` для привязки, получения и удаления вложений;
- JWT-аутентификация по общему контракту `svc-sso`;
- WebSocket через `gorilla/websocket`.

## Хранение данных

```text
chats
  id, name, is_group, last_message_at

chatusers
  user_id, chat_id, role (common | admin | owner)

messages
  id, user_id, chat_id, text, created_at,
  reply_to_message_id, forwarded_from_user_id

message_attachments
  message_id, media_id, position
```

Сообщение может быть без текста, если у него есть вложения. Максимум
5 вложений на сообщение. Текст ограничен 4096 символами.

## HTTP API

Все ручки требуют `Authorization: Bearer <access-token>` и публикуются через
nginx по префиксу `/api/chat/`.

```text
GET    /chats?filter=all|personal|group
POST   /chats/personal
POST   /chats/group
GET    /chats/{chatId}
PUT    /chats/{chatId}
DELETE /chats/{chatId}

GET    /chatusers/{chatId}
POST   /chatusers/{chatId}
PUT    /chatusers/{chatId}/{userId}
DELETE /chatusers/{chatId}/{userId}

GET    /chats/{chatId}/messages?from=&count=
POST   /chats/{chatId}/messages
POST   /chats/{chatId}/messages/forward
PUT    /messages/{msgId}
DELETE /messages/{msgId}

GET    /media/{mediaId}?variant=thumb|full
POST   /ws-ticket
GET    /connect?ticket=<one-time-ticket>
```

- `POST /chats/personal` — `{ "user_name": "alice" }`; создаёт личный чат
  с указанным пользователем.
- `POST /chats/group` — `{ "name": "...", "user_names": ["alice"] }`;
  создатель становится владельцем.
- `PUT /chats/{chatId}` — переименование, минимум роль `admin`.
- `DELETE /chats/{chatId}` — удаление, только роль `owner`.
- `POST /chats/{chatId}/messages` — JSON
  `{ "text": "...", "attachment_ids": ["..."], "reply_to_message_id": "..." }`.
  `text` и `attachment_ids` могут быть пустыми по отдельности, но не оба
  сразу.
- `POST /chats/{chatId}/messages/forward` — `{ "message_id": "..." }`;
  пересылка сохраняет автора, текст и вложения.
- `PUT /messages/{msgId}` — редактирование своего не пересланного сообщения.
- `DELETE /messages/{msgId}` — своё сообщение; модератор с более высокой
  ролью может удалить чужое.
- история сообщений сортируется от новых к старым, `count` по умолчанию 20,
  максимум 100, курсор `from` — UUIDv7.

### Роли

Иерархия: `common` < `admin` < `owner`.

- `owner` удаляет чат и управляет владельцами;
- `admin` переименовывает чат и управляет участниками;
- нельзя удалить последнего владельца чата;
- проверки ролей выполняются на сервере.

## WebSocket

Браузер не может передать `Authorization` в WebSocket handshake, поэтому
используется двухшаговый flow:

1. `POST /ws-ticket` с access-JWT возвращает одноразовый тикет;
2. клиент открывает `/ws?ticket=...`, nginx проксирует это в `/connect`.

Тикет одноразовый, живёт 30 секунд (`WS_TICKET_TTL_SECONDS`). Количество
одновременных соединений одного пользователя ограничено `WSCONNS_PER_USER`
(по умолчанию 10; `conntracker`, пока in-memory на реплику).

События доставляются участникам чата:

- `CREATE_MESSAGE`, `UPDATE_MESSAGE`, `DELETE_MESSAGE`;
- `CREATE_CHAT`, `UPDATE_CHAT`, `DELETE_CHAT`;
- `CREATE_CHATUSER`, `UPDATE_CHATUSER`, `DELETE_CHATUSER`.

### Доставка между репликами

События публикуются в Redis Pub/Sub канал `chat:ws:events`
(`WS_EVENT_CHANNEL`). Каждая реплика `svc-chat` подписана на этот канал,
получает все события и передаёт их только WebSocket-соединениям, открытым на
ней. Поэтому несколько реплик работают без sticky sessions: HTTP-запрос может
попасть на один под, а WebSocket пользователя — на другой; вкладки одного
пользователя на разных подах получат событие каждая.

Pub/Sub не хранит события и доставляет их по принципу at-most-once. Если
Redis недоступен, ошибка публикации логируется, но HTTP-запрос не падает:
сообщение уже сохранено в PostgreSQL. При разрыве WebSocket-соединения
клиент переподключается автоматически.

## Вложения

- Браузер загружает файл напрямую в `svc-media`
  (`POST /api/media/uploads?purpose=chat`).
- `svc-chat` передаёт в `svc-media` только `media_id` при создании
  сообщения.
- Изображения (`kind=image`) показываются как галерея, документы
  (`kind=document`) — как карточки с именем и размером.
- Документы отдаются только как скачиваемые файлы
  (`Content-Disposition: attachment`); публичного URL у вложений чата нет.
- `GET /media/{mediaId}` проверяет, что запрашивающий состоит в чате,
  которому принадлежит сообщение. Посторонний получает `404`.
- При пересылке используется `link`: вложение переиспользуется без проверки
  владельца, доступ всё равно ограничен участниками целевого чата.
- При удалении сообщения или чата вложения отвязываются; если на файл не
  осталось ссылок, `svc-media` удаляет объекты из MinIO.

Ограничения размера и формата задаёт `svc-media`: до 10 МБ на файл,
изображения JPEG/PNG/WebP обрабатываются, остальные форматы хранятся как
документы.

## Профили и кеш

`svc-chat` не обращается к `svc-sso` и не читает `user-events`.

- данные пользователей запрашиваются по gRPC у `svc-profile`;
- логин, никнейм и аватар кешируются в Redis под ключом
  `user_info:<user_id>` на `LOGIN_CACHE_TTL` часов (по умолчанию 12);
- консьюмер `profile-events` обновляет кеш при `PROFILE_UPDATED`, сравнивая
  `revision`, чтобы не применить устаревшее событие;
- отображаемое имя — `nickname` с fallback на `login`.

## Аутентификация

JWT проверяется локально тем же секретом, `issuer` и `audience`, что в
остальных сервисах:

- `Authorization: Bearer <token>`;
- подпись HS256;
- поля `id`, `userName`, `sid`, `iss`, `aud`, `exp`;
- контекст запроса получает `userID` и `login`.

WebSocket использует отдельный middleware, который проверяет одноразовый
тикет и кладёт `userID` в контекст.

## Конфигурация

Переменные окружения лежат в `svc-chat/.env` и корневом `.env`:

| Переменная | Назначение |
| --- | --- |
| `PORT` | HTTP-порт (`8080`) |
| `PROFILE_GRPC_URL` | gRPC-адрес `svc-profile` |
| `MEDIA_URL`, `MEDIA_INTERNAL_TOKEN`, `MEDIA_TIMEOUT` | доступ к `svc-media` |
| `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE` | общий контракт JWT |
| `DB_*`, `POSTGRES_*` | PostgreSQL |
| `REDIS_*` | Redis |
| `KAFKA_HOST`, `KAFKA_PORT` | Kafka |
| `LOGIN_CACHE_TTL` | TTL кеша пользователей, часы |
| `WSCONNS_PER_USER` | лимит одновременных WebSocket-соединений пользователя |
| `WS_TICKET_TTL_SECONDS` | время жизни одноразового тикета |
| `WS_EVENT_CHANNEL` | Redis Pub/Sub канал событий WebSocket между репликами (по умолчанию `chat:ws:events`) |
| `REQUEST_TIMEOUT`, `MAX_REQUEST_BODY_BYTES` | HTTP-лимиты |
| `RATE_LIMIT_*` | per-user Redis token bucket: классы `read`/`write`/`content`/`heavy` и `RATE_LIMIT_REDIS_KEY_PREFIX` (см. `.env.example`, [docs/rate-limiting.md](../docs/rate-limiting.md)) |
| `ENV`, `LOG_LEVEL` | окружение и логирование |

## Миграции

```bash
make migrate-chat
```

или

```bash
go run ./cmd/migrate
```

Миграции встроены в бинарник через `migrations/embed.go`.

## Запуск в составе iChat

Сервис описан в корневом `docker-compose.yaml`:

- `chat-app` — HTTP и WebSocket, порт `8080` внутри Docker-сети;
- `chat-db` — PostgreSQL, порт `5432` внутри Docker-сети;
- `chat-redis` — Redis, порт `6379` внутри Docker-сети;
- `chat-db-migrate` — одноразовые миграции.

В локальном `docker-compose.yaml` (`make up`) порты сервисов опубликованы на
хосте только через `127.0.0.1`: HTTP `8080`, PostgreSQL `5432`, Redis `6379`;
`nginx` доступен на порту `80`.

nginx проксирует:

- `/api/chat/` → `chat-app:8080`;
- `/ws/` → `chat-app:8080/connect` (WebSocket upgrade).
