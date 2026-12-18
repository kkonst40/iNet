# svc-feed

Сервис новостной ленты (мини-соцсети) приложения [iChat](https://github.com/kkonst40/iChat).

Отвечает за:

- односторонние подписки пользователей;
- ленту постов пользователей, на которых подписан текущий пользователь (включая свои посты);
- посты и профили пользователей;
- лайки постов;
- комментарии в виде дерева любой глубины.

## Стек

- Go 1.27;
- PostgreSQL 17 (`feed-db`);
- Redis 8 (`feed-redis`) — кеш логинов, никнеймов и аватаров;
- Kafka — консьюмер `profile-events` с отдельной consumer group
  `feed-profile-consumer-group`;
- gRPC-клиент `svc-profile` для проверки пользователей и получения
  `login`, `nickname` и `avatar_url`;
- HTTP-клиент `svc-media` для привязки и получения метаданных фотографий постов.

## API

Все эндпоинты требуют JWT в `Authorization: Bearer <token>`.
Сервис публикуется через nginx по префиксу `/api/feed/`.

```text
GET    /feed?from=&count=
POST   /posts
GET    /posts/{postId}
DELETE /posts/{postId}
GET    /users/{userId}/posts?from=&count=

POST   /posts/{postId}/likes
DELETE /posts/{postId}/likes

GET    /posts/{postId}/comments?from=&count=
POST   /posts/{postId}/comments
DELETE /comments/{commentId}

PUT    /users/{userId}/subscription
DELETE /users/{userId}/subscription
GET    /users/{userId}/followers?from=&count=
GET    /users/{userId}/following?from=&count=

GET    /users/by-login?login=alice
GET    /users/{userId}
```

`count` по умолчанию 20, максимум 100. Курсоры `from` — UUIDv7
(пост/корневой комментарий/подписка), сортировка — от свежих к старым.
Ответы списков содержат `next_cursor`; его нужно передавать обратно в `from`
для загрузки следующей страницы.

`POST /posts` принимает JSON `{ "text": "...", "photo_ids": ["..."] }`.
Текст поста — до 5000 символов. Допускается до 10 фото; текст может быть
пустым, если есть хотя бы одно фото. Фото сначала загружаются в `svc-media`
через `POST /api/media/uploads?purpose=post`. В ответах ленты, поста и постов
пользователя есть массив `photos` с `url`, `thumb_url`, размерами и позицией.
Удалить пост может только его автор; при удалении фотографии отвязываются от
поста.

Комментарий содержит до 2000 символов и может иметь `parent_comment_id`;
ответы возвращаются вложенным деревом.

`GET /users/{userId}` и `GET /users/by-login` возвращают `id`, `login`,
`nickname`, `posts_count`, `followers_count`, `following_count`,
`is_following` и `is_me`. В ответах с пользователями отдаются и `login`, и
`nickname`; для отображения следует использовать `nickname` с fallback на
`login`.

## Rate limiting

Запросы лимитируются по пользователю (`user_id` из JWT) через Redis token
bucket в `feed-redis` (ключи `ratelimit:svc-feed:*`): классы `read` (20 rps /
burst 40), `write` (2/10) и `content` (1/5 — создание постов и комментариев).
На отказ `429` отдаются `Retry-After` и `RateLimit-*`. Переменные
`RATE_LIMIT_*` описаны в `.env.example` (см. [`docs/rate-limiting.md`](../docs/rate-limiting.md)).

## Миграции

```bash
make migrate-feed
```

или

```bash
go run ./cmd/migrate
```

## Запуск в составе iChat

Сервис описан в корневом `docker-compose.yaml` как `feed-app` (порт `8080`
внутри Docker-сети), база — `feed-db` (порт `5432` внутри Docker-сети),
Redis — `feed-redis` (порт `6379` внутри Docker-сети).

В локальном `docker-compose.yaml` (`make up`) порты сервисов опубликованы на
хосте только через `127.0.0.1`: `feed-app` — `8082`, `feed-db` — `5434`,
`feed-redis` — `6381`; `nginx` доступен на порту `80`.
