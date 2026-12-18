# svc-profile

Сервис профилей пользователей приложения [iChat](https://github.com/kkonst40/iChat).

## Почему `svc-profile`

`user-service` звучит так, будто сервис владеет учётными записями и заменяет
`svc-sso`. На самом деле учётные записи, пароли и сессии остаются в
`svc-sso`, а новый сервис владеет только публичными данными профиля.
Поэтому выбран `svc-profile`: граница ответственности читается из
названия, а `svc-sso` остаётся единственным источником истины для логина и
аутентификации.

## Что хранится

- `user_id` — UUID пользователя из `svc-sso`;
- `login` — синхронизированная копия логина из `svc-sso`;
- `nickname` — отображаемое имя, **не уникальное**; пользователь может менять
  его сколько угодно (как никнеймы в Steam/Telegram);
- `bio` — необязательное описание;
- `birth_date` — необязательная дата рождения (`YYYY-MM-DD`);
- `photo_key` — ключ оригинала фото в MinIO; фото необязательно;
- `photo_thumb_key` — ключ сгенерированного квадратного аватара;
- `revision` — монотонно растущая версия профиля для `profile-events`;
- `source_login_version` — последняя применённая версия логина из `svc-sso`;
- `created_at`, `updated_at`.

Паролей, refresh-токенов и сессий здесь нет — это зона `svc-sso`.

## Стек

- Go 1.27;
- PostgreSQL 17 (`profile-db`);
- Kafka — консьюмер `user-events` с собственной consumer group
  `profile-consumer-group`;
- MinIO (S3 API) для фотографий (`profile-media`);
- gRPC-клиент `svc-sso` для ленивого создания профилей;
- gRPC-сервер для других сервисов: `svc-chat` и `svc-feed` получают
  логины, никнеймы и аватары;
- Kafka producer + outbox для топика `profile-events`;
- JWT-аутентификация по тому же контракту, что в `svc-chat` и
  `svc-feed`;
- Redis 8 (`profile-redis`) — только per-user/IP rate limiting (token bucket).

Redis используется исключительно для rate limiting: ключи
`ratelimit:svc-profile:*` и счётчики `middleware.LimitUser`/`LimitIP`.

## API

Все API-эндпоинты, кроме `GET /profiles/{userId}/avatar`, требуют
`Authorization: Bearer <access-token>`. Сервис публикуется через nginx по
префиксу `/api/profile/`. Публично доступны редирект на аватар и сами файлы
фотографий через `/media/`.

```text
GET    /me
PUT    /me
POST   /me/photo
DELETE /me/photo

GET    /profiles/{userId}
GET    /profiles/by-login?login=alice
GET    /profiles/{userId}/avatar
GET    /avatars?ids=<uuid>,<uuid>
```

### `GET /me`

Возвращает профиль текущего пользователя. Если профиля ещё нет, он создаётся
лениво по данным из JWT (`id` и `userName`), а `nickname` по умолчанию равен
логину.

```json
{
  "id": "0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10",
  "login": "alice",
  "nickname": "Alice",
  "photo_url": "/media/users/0197c1a2-.../0197c1a2-....jpg",
  "avatar_url": "/media/users/0197c1a2-.../0197c1a2-..._avatar.jpg",
  "bio": "Backend developer",
  "birth_date": "2000-01-31",
  "created_at": "2026-12-11T10:00:00Z",
  "updated_at": "2026-12-11T10:00:00Z"
}
```

`photo_url`, `avatar_url`, `bio` и `birth_date` при отсутствии значения
сериализуются как `null`.

### `PUT /me`

Полностью заменяет редактируемые поля. `bio` и `birth_date` можно очистить,
передав пустую строку или `null`.

```json
{
  "nickname": "Alice",
  "bio": "Backend developer",
  "birth_date": "2000-01-31"
}
```

Ограничения по умолчанию: никнейм — до 64 символов и не пустой; био — до 500
символов; дата рождения — не в будущем и не раньше 1900 года.

### `POST /me/photo`

`multipart/form-data`, поле файла — `photo`. Поддерживаются JPEG, PNG, WebP и
GIF размером до 5 МиБ. Новое фото заменяет предыдущее, старый объект удаляется
из MinIO.

При загрузке сервис сразу генерирует уменьшенный аватар `256×256`:
center-crop в квадрат, JPEG для непрозрачных изображений и PNG для источников
с прозрачностью. Анимированные GIF уменьшаются по первому кадру;
анимированный WebP текущим декодером не поддерживается и отклоняется.

Ответ — обновлённый профиль.

### `DELETE /me/photo`

Удаляет оригинал и аватар из MinIO, очищает `photo_key` и `photo_thumb_key`.
Возвращает `204 No Content`.

### `GET /profiles/{userId}` и `GET /profiles/by-login?login=...`

Профиль пользователя. Данные публичные, но ручки требуют JWT, как и
остальные профильные эндпоинты. Если профиль ещё не создан (пользователь ни
разу не открывал свой профиль), логин разрешается через gRPC `svc-sso`, а
запись создаётся лениво. Это позволяет показывать профиль любого
зарегистрированного пользователя, не заводя отдельный `USER_CREATED`-event.

### `GET /profiles/{userId}/avatar`

Публичный endpoint без JWT. Возвращает `302` на `/media/<avatar_key>`.
Позволяет использовать стабильный URL без раскрытия ключа объекта; текущие
клиенты в основном получают `avatar_url` через батч `GET /avatars`. Ответ
помечен `Cache-Control: no-cache`, потому что новый аватар меняет цель
редиректа. Профиль и аватар не создаются: для неизвестного пользователя или
пользователя без фото возвращается `404`.

### `GET /avatars?ids=<uuid>,<uuid>`

Батч-ручка для `svc-chat` и `svc-feed`. Требует JWT. За один запрос можно
передать до 100 UUID. Повторяющиеся ID схлопываются, порядок ответа
сохраняется.

```json
{
  "avatars": [
    {
      "user_id": "0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10",
      "avatar_url": "/media/users/0197c1a2-.../0197c1a2-..._avatar.jpg"
    },
    {
      "user_id": "0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b11",
      "avatar_url": null
    }
  ]
}
```

Пользователи без профиля или без фото возвращаются с `avatar_url: null`.

## gRPC API

Внутренний контракт описан в `proto/profile.proto` и слушает `GRPC_PORT`
(по умолчанию `50051`). Он нужен сервисам, которые показывают публичные имена
пользователей.

```proto
service ProfileService {
  rpc GetUsersByIDs (GetUsersByIDsRequest) returns (GetUsersResponse);
  rpc GetUsersByLogins (GetUsersByLoginsRequest) returns (GetUsersResponse);
}

message UserInfo {
  string id = 1;
  string login = 2;
  string nickname = 3;
  int64 revision = 4;
  string avatar_url = 5;
}
```

- `GetUsersByIDs` — батч по UUID; для отсутствующих профилей логин
  разрешается через `svc-sso`, запись создаётся лениво;
- `GetUsersByLogins` — батч по логинам; используется при создании чатов,
  никнейм берётся из профиля;
- `avatar_url` — ссылка на уменьшенный аватар; пустая строка, если фото нет;
- неизвестные пользователи просто отсутствуют в ответе.

`svc-chat` и `svc-feed` кешируют `login`, `nickname` и `avatar_url` в Redis
и не ходят в `svc-sso` напрямую. `revision` позволяет отбрасывать устаревшие
события при обновлении кэша.

## События `profile-events`

После изменения профиля (никнейм, био, дата рождения, фото) или смены логина
публикуется событие `PROFILE_UPDATED` в Kafka-топик `profile-events`
(контракт — `docs/profile-events.md`). Запись в `profile_outbox` выполняется
в одной транзакции с изменением `profiles`, поэтому событие не теряется при
падении между коммитом БД и отправкой в Kafka. В payload передаются
`login`, `nickname`, `avatar_url` и `revision`.

`LOGIN_UPDATE` из `svc-sso` применяется только если `login_version` больше
`profiles.source_login_version`. Это защищает логин от отката при повторной
или переставленной доставке.

## Аутентификация

Сервис проверяет access-JWT локально, тем же секретом и с теми же
`issuer`/`audience`, что `svc-chat` и `svc-feed`:

- `Authorization: Bearer <token>`;
- подпись HS256;
- `iss`, `aud`, `exp`;
- `id` — UUID пользователя;
- `userName` — логин на момент выпуска токена.

Сервис не ходит в `svc-sso` на каждый запрос. Контекст запроса получает
`userID` и `login`, как в `svc-chat`.

## Синхронизация логина

`svc-sso` публикует `LOGIN_UPDATE` в `user-events`. `svc-profile`
читает топик отдельной consumer group `profile-consumer-group` и выполняет
идемпотентный `UPDATE profiles SET login = ... WHERE user_id = ...`.

Если профиль ещё не создан, событие создаёт его с `nickname = login` и
публикует `PROFILE_UPDATED`. События с `login_version` не больше
`profiles.source_login_version` игнорируются, поэтому повторная или
переставленная доставка не откатывает логин. При первом создании профиля
логин также может прийти из JWT или gRPC `svc-sso`.

## Фотографии, аватары и MinIO

- Бакет: `profile-media`;
- оригинал: `users/<user_id>/<uuid-v7>.<ext>`;
- аватар: `users/<user_id>/<uuid-v7>_avatar.jpg` или `..._avatar.png`;
- ключи хранятся в `profiles.photo_key` и `profiles.photo_thumb_key`;
- клиенту возвращается относительный URL `/media/<key>`;
- nginx проксирует `/media/` в MinIO, бакет доступен на чтение;
- запись в бакет возможна только с учётными данными сервиса;
- при старте сервис сам создаёт бакет и включает анонимное чтение объектов.

Аватар генерируется синхронно при загрузке. Размер, качество JPEG и лимиты
исходного изображения настраиваются через `AVATAR_*`. Если декодирование или
превышение лимитов не удалось, загрузка отклоняется.

Уникальный ключ на каждую загрузку позволяет безопасно кешировать и оригинал,
и аватар на 24 часа. Батч-ручка `GET /avatars` отдаёт `avatar_url` для
`svc-chat` и `svc-feed`; оба сервиса кешируют результат в Redis.

## Конфигурация

Переменные окружения лежат в `svc-profile/.env`:

| Переменная | Назначение |
| --- | --- |
| `PORT` | HTTP-порт внутри Docker-сети (`8080`) |
| `GRPC_PORT` | gRPC-порт внутри Docker-сети (`50051`) |
| `SSO_URL` | gRPC-адрес `svc-sso` |
| `ENV`, `LOG_LEVEL` | окружение и логирование |
| `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE` | общий контракт JWT (из корневого `.env`) |
| `DB_*`, `POSTGRES_*` | PostgreSQL |
| `KAFKA_HOST`, `KAFKA_PORT` | Kafka (consumer `user-events`, producer `profile-events`) |
| `S3_ENDPOINT` | внутренний адрес MinIO (`minio:9000`) |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | ключи доступа |
| `S3_BUCKET` | бакет фотографий |
| `S3_REGION`, `S3_USE_SSL` | параметры S3-клиента |
| `S3_PUBLIC_BASE_URL` | публичный префикс URL (`/media`) |
| `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD` | root-доступ к контейнеру MinIO (в dev совпадает с `S3_*`) |
| `NICKNAME_MAX_LENGTH`, `BIO_MAX_LENGTH` | ограничения полей |
| `PHOTO_MAX_BYTES` | максимальный размер фото |
| `AVATAR_SIZE_PX` | размер квадратного аватара (`256`) |
| `AVATAR_JPEG_QUALITY` | качество JPEG-аватара (`85`) |
| `AVATAR_MAX_SOURCE_PIXELS` | максимум пикселей исходного изображения |
| `AVATAR_MAX_SOURCE_DIMENSION` | максимум ширины/высоты исходного изображения |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `REDIS_DB` | Redis для rate limiting (по умолчанию `profile-redis:6379`) |
| `RATE_LIMIT_*` | per-user классы `read`/`write`/`heavy`, отдельный `RATE_LIMIT_PUBLIC_READ_*` (100/200) для анонимного `GET /profiles/{id}/avatar` по IP, префикс ключей (см. `.env.example`, [docs/rate-limiting.md](../docs/rate-limiting.md)) |

## Миграции

```bash
make migrate-profile
```

или

```bash
go run ./cmd/migrate
```

Миграции встроены в бинарник через `migrations/embed.go`.

## Бэкфилл аватаров

Для профилей, у которых есть оригинал фото, но ещё нет `photo_thumb_key`:

```bash
make backfill-avatars
```

или внутри запущенного контейнера:

```bash
docker compose run --rm profile-app ./backfill-avatars
```

Команда идемпотентна: обрабатывает профили батчами, генерирует аватар и
обновляет строку только если `photo_key` не изменился. Ошибки по отдельным
профилям логируются, обработка остальных продолжается.

## Тесты

```bash
go test ./...
golangci-lint run
```

Интеграционные тесты поднимают PostgreSQL и Kafka через testcontainers,
поэтому нужен Docker:

```bash
go test -tags=integration -count=1 ./internal/integration/...
```

## Запуск в составе iChat

Сервис описан в корневом `docker-compose.yaml`:

- `profile-app` — HTTP-приложение, порт `8080`, и gRPC-сервер, порт `50051`
  внутри Docker-сети;
- `profile-db` — PostgreSQL, порт `5432` внутри Docker-сети;
- `profile-redis` — Redis для rate limiting, порт `6379` внутри Docker-сети;
- `profile-db-migrate` — одноразовые миграции;
- `minio` — общее объектное хранилище (аватарки и фото постов/чата), порты
  `9000` (API) и `9001` (консоль) внутри Docker-сети.

В локальном `docker-compose.yaml` (`make up`) порты сервисов опубликованы на
хосте только через `127.0.0.1`: HTTP `8083`, gRPC `50052`, PostgreSQL `5435`,
Redis `6382`, MinIO — `9002` (API) и `9003` (консоль); `nginx` доступен на
порту `80`.

Официальные образы MinIO больше не публикуются в Docker Hub, поэтому в compose
закреплён образ `bitnamilegacy/minio:2025.7.23-debian-12-r5` — это обычный
сервер MinIO с S3 API. Бакет `profile-media` и политика публичного чтения
создаются самим сервисом при старте.

Первая Docker-сборка скачивает модули MinIO SDK (около 200 МБ). Кэш
`/go/pkg/mod` сохраняется между сборками, поэтому прерванную загрузку можно
продолжить повторным запуском:

```bash
docker compose build --progress=plain profile-app
```

Если `proxy.golang.org` недоступен из Docker, прокси можно переопределить:

```bash
docker compose build --progress=plain \
  --build-arg GOPROXY=https://goproxy.io,direct \
  profile-app
```

nginx проксирует:

- `/api/profile/` → `profile-app:8080`;
- `/media/` → `minio:9000/profile-media/`.

## Ограничения текущей версии

- Удаление пользователя в `svc-sso` пока не публикует событие, поэтому
  профиль и фото не удаляются автоматически. Для production-сценария стоит
  добавить `USER_DELETED` в контракт `user-events` и обработать его здесь.
- `login` — денормализованная копия. Источник истины — `svc-sso`;
  расхождение устраняется через `LOGIN_UPDATE` и ленивое создание профиля.
