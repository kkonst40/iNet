# svc-media

Сервис хранения и обработки файлов приложения [iChat](https://github.com/kkonst40/iChat).
Владеет фотографиями постов и вложениями чата: изображениями и документами.
Фотографии профилей принадлежат `svc-profile`, а не этому сервису.

## Что делает сервис

- принимает один файл за запрос;
- проверяет размер, формат и размеры изображения;
- разворачивает изображения по EXIF, пережимает их и создаёт превью;
- сохраняет документы чата без обработки, с оригинальным именем;
- хранит метаданные файлов в PostgreSQL;
- складывает объекты в MinIO;
- привязывает файлы к постам и сообщениям чата;
- поддерживает переиспользование вложений при пересылке сообщений;
- удаляет осиротевшие объекты и просроченные загрузки;
- отдаёт публичные URL фотографий постов и внутренний контент для других
  сервисов.

## Стек

- Go 1.27;
- PostgreSQL 17 (`media-db`) — `media_assets` и `media_links`;
- MinIO/S3 — общий контейнер `minio` с бакетами `media-public` и
  `media-private`;
- Redis 8 (`media-redis`) — только per-user rate limiting (token bucket);
- JWT-аутентификация для публичных ручек;
- внутренний токен `X-Internal-Token` для service-to-service API;
- обработка изображений через `disintegration/imaging`.

Kafka не используется: сервис не публикует события. Redis используется только
для rate limiting (ключи `ratelimit:svc-media:*`); внутренние ручки
`/internal/media/*` не лимитируются.

## Хранение данных

```text
media_assets
  id, owner_id, purpose (post | chat), visibility (public | private),
  kind (image | document), file_name,
  bucket, object_key, thumb_key,
  content_type, size_bytes,
  thumb_content_type, thumb_size_bytes,
  width, height,
  status (pending | attached | deleting),
  created_at, expires_at

media_links
  media_id, resource_type (post | chat_message), resource_id, created_at
```

- `purpose=post` — фотографии постов, бакет `media-public`;
- `purpose=chat` — вложения чата, бакет `media-private`;
- `kind=image` — изображение с превью и размерами;
- `kind=document` — произвольный файл чата без превью и размеров;
- у документа `thumb_key`, `thumb_size_bytes`, `width`, `height` пустые или
  нулевые.

## Жизненный цикл файла

1. Пользователь загружает файл через `POST /api/media/uploads`.
2. Создаётся `media_assets` со статусом `pending` и TTL 24 часа.
3. `svc-feed` или `svc-chat` привязывает файл через внутренний `attach`.
4. Статус становится `attached`, `expires_at` очищается.
5. При удалении ресурса вызывается `detach`.
6. Если на файл больше нет ссылок, он переходит в `deleting`, объекты MinIO
   и строка БД удаляются.

Для постов файл принадлежит одному посту. Для сообщений чата разрешено
переиспользование одного файла несколькими сообщениями — так работает
пересылка. Проверка владельца выполняется при `attach`; при `link`
владелец не проверяется, потому что доступ к контенту всё равно
контролируется членством в чате.

Фоновая очистка запускается раз в 60 минут (`MEDIA_CLEANUP_INTERVAL_MINUTES`)
и обрабатывает до 100 записей за проход. Она удаляет просроченные `pending`
и завершает незавершённые `deleting`.

## Публичные endpoints

Все ручки требуют `Authorization: Bearer <access-token>` и публикуются через
nginx по префиксу `/api/media/`.

```text
POST   /uploads?purpose=post|chat
DELETE /uploads/{mediaId}
```

`POST /uploads` — `multipart/form-data`. Основное имя поля — `file`; для
обратной совместимости принимается `photo`. В ответе:

```json
{
  "id": "...",
  "kind": "image",
  "file_name": "photo.jpg",
  "width": 1600,
  "height": 1200,
  "content_type": "image/jpeg",
  "size": 245000,
  "url": "/media/posts/<owner>/<media>.jpg",
  "thumb_url": "/media/posts/<owner>/<media>_thumb.jpg"
}
```

Для чата `url` и `thumb_url` пустые: у приватных файлов нет публичного
адреса. `DELETE /uploads/{mediaId}` удаляет только свою загрузку в статусе
`pending`.

Максимальный размер файла — 10 МБ (`MEDIA_MAX_UPLOAD_BYTES`).

## Внутренние endpoints

Доступны только внутри Docker-сети с заголовком `X-Internal-Token`.
nginx не пропускает `/api/media/internal/` наружу.

```text
POST /internal/media/attach
POST /internal/media/link
POST /internal/media/detach
GET  /internal/media/assets?ids=<uuid>,<uuid>
GET  /internal/media/assets/{mediaId}/content?variant=full|thumb
```

- `attach` — привязать загруженные файлы к посту или сообщению с проверкой
  владельца;
- `link` — привязать существующее вложение чата к другому сообщению без
  проверки владельца (пересылка);
- `detach` — отвязать все файлы ресурса и удалить осиротевшие;
- `assets` — батч-метаданные для `svc-feed`/`svc-chat`;
- `content` — поток файла; для изображения `inline`, для документа
  `Content-Disposition: attachment`.

## Обработка изображений

Поддерживаются JPEG, PNG и WebP. GIF и остальные форматы для чата
сохраняются как документы; посты принимают только изображения.

- EXIF-ориентация применяется автоматически;
- максимальный исходник — 8192 px по стороне и 25 млн пикселей;
- пост: полное изображение до 2048 px, превью до 640 px;
- чат: полное изображение до 1600 px, превью до 320 px;
- непрозрачные изображения пережимаются в JPEG с качеством 85;
- изображения с прозрачностью сохраняются в PNG;
- уникальный ключ объекта на каждую загрузку позволяет кешировать файлы
  надолго.

Документы чата не декодируются и не пережимаются. Они отдаются с
`X-Content-Type-Options: nosniff` и `Content-Disposition: attachment`, чтобы
браузер не открывал их inline. Запрос `variant=thumb` для документа
возвращает `404`.

## Buckets и URL

- `media-public` — фотографии постов; анонимное чтение включено, nginx
  отдаёт их по `/media/posts/`;
- `media-private` — вложения чата; публичной политики нет, доступ только
  через `svc-chat`;
- ключи: `<owner_id>/<media_id>.<ext>` и
  `<owner_id>/<media_id>_thumb.<ext>`;
- `S3_PUBLIC_BASE_URL` по умолчанию `/media/posts`.

`svc-chat` проксирует приватный контент через
`GET /api/chat/media/{mediaId}` и сам проверяет членство в чате.

## Конфигурация

Переменные окружения лежат в `svc-media/.env` и корневом `.env`:

| Переменная | Назначение |
| --- | --- |
| `PORT` | HTTP-порт внутри Docker-сети (`8080`) |
| `MEDIA_INTERNAL_TOKEN` | токен внутреннего API |
| `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE` | общий контракт JWT |
| `DB_*`, `POSTGRES_*` | PostgreSQL |
| `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` | MinIO |
| `S3_PUBLIC_BUCKET`, `S3_PRIVATE_BUCKET` | имена бакетов |
| `S3_REGION`, `S3_USE_SSL`, `S3_PUBLIC_BASE_URL` | параметры S3 |
| `MEDIA_MAX_UPLOAD_BYTES` | максимальный размер файла |
| `MEDIA_MAX_SOURCE_PIXELS`, `MEDIA_MAX_SOURCE_DIMENSION` | лимиты исходника |
| `MEDIA_POST_FULL_DIMENSION`, `MEDIA_POST_THUMB_DIMENSION` | размеры фото поста |
| `MEDIA_CHAT_FULL_DIMENSION`, `MEDIA_CHAT_THUMB_DIMENSION` | размеры фото чата |
| `MEDIA_JPEG_QUALITY` | качество JPEG |
| `MEDIA_PENDING_TTL_HOURS` | TTL незакреплённой загрузки |
| `MEDIA_CLEANUP_INTERVAL_MINUTES` | период фоновой очистки |
| `MEDIA_MAX_CONCURRENT_JOBS` | параллельная обработка изображений |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `REDIS_DB` | Redis для rate limiting (по умолчанию `media-redis:6379`) |
| `RATE_LIMIT_*` | per-user классы `write`/`heavy` и префикс ключей (см. `.env.example`, [docs/rate-limiting.md](../docs/rate-limiting.md)) |
| `ENV`, `LOG_LEVEL` | окружение и логирование |

## Миграции

```bash
make migrate-media
```

или

```bash
go run ./cmd/migrate
```

Миграции встроены в бинарник через `migrations/embed.go`.

## Проверки

```bash
go test ./...
golangci-lint run
```

Интеграционные тесты сами поднимают PostgreSQL через testcontainers, поэтому
нужен только запущенный Docker:

```bash
go test -tags=integration ./internal/integration
```

## Запуск в составе iChat

Сервис описан в корневом `docker-compose.yaml`:

- `media-app` — HTTP-приложение, порт `8080` внутри Docker-сети;
- `media-db` — PostgreSQL, порт `5432` внутри Docker-сети;
- `media-redis` — Redis для rate limiting, порт `6379` внутри Docker-сети;
- `media-db-migrate` — одноразовые миграции;
- `minio` — общее объектное хранилище, порты `9000` (API) и `9001`
  (консоль) внутри Docker-сети.

В локальном `docker-compose.yaml` (`make up`) порты сервисов опубликованы на
хосте только через `127.0.0.1`: `media-app` — `8084`, `media-db` — `5436`,
`media-redis` — `6383`, MinIO — `9002` (API) и `9003` (консоль); `nginx`
доступен на порту `80`.

При старте сервис сам создаёт бакеты и включает анонимное чтение для
`media-public`.

nginx проксирует:

- `/api/media/` → `media-app:8080`;
- `/media/posts/` → `minio:9000/media-public/`.
