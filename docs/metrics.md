# Метрики, Prometheus, Grafana и алерты

В сервисах используется библиотека `github.com/prometheus/client_golang`.
Каждый сервис (`svc-sso`, `svc-chat`, `svc-feed`, `svc-profile`, `svc-media`)
поднимает отдельный HTTP-сервер метрик на порту `METRICS_PORT` (по умолчанию
`9090`) и отдаёт их по пути `/metrics`. Основной HTTP-порт, nginx и middleware
аутентификации/rate-limit/access-log метрики не обслуживают: `/metrics`
доступен только внутри Docker-сети (в локальном `docker-compose.yaml` — на `127.0.0.1`).

В каждом сервисе есть пакет `internal/observability/metrics`:

- собственный `prometheus.Registry` (не глобальный);
- стандартные коллекторы `GoCollector` и `ProcessCollector`;
- `build_info{service, version}` — версия берётся из `internal/buildinfo`
  (ldflags `internal/buildinfo.Version`), иначе из build info или `dev`;
- определения и helper-функции для всех метрик сервиса;
- `NewServer(addr)` — HTTP-сервер только с `GET /metrics`.

## Конфигурация

| Переменная | Назначение |
| --- | --- |
| `METRICS_PORT` | порт сервера метрик внутри контейнера/процесса, по умолчанию `9090` |

В локальном `docker-compose.yaml` метрики сервисов и UI Prometheus опубликованы
только на `127.0.0.1`:

| Сервис | Порт метрик на хосте | URL |
| --- | --- | --- |
| `svc-sso` | `9101` | `http://127.0.0.1:9101/metrics` |
| `svc-chat` | `9102` | `http://127.0.0.1:9102/metrics` |
| `svc-feed` | `9103` | `http://127.0.0.1:9103/metrics` |
| `svc-profile` | `9104` | `http://127.0.0.1:9104/metrics` |
| `svc-media` | `9105` | `http://127.0.0.1:9105/metrics` |
| Prometheus UI | `9090` | `http://127.0.0.1:9090` |
| Alertmanager UI | `9093` | `http://127.0.0.1:9093` |
| Grafana UI | `3000` | `http://127.0.0.1:3000` |

Prometheus в `docker-compose.yaml` запускается с
`--web.enable-remote-write-receiver`, чтобы принимать метрики нагрузочных
прогонов k6 (см. [`load/README.md`](../load/README.md)). В prod/preprod
( Kubernetes) порты и ingress настраиваются отдельно.
Конфигурация scrape-целей лежит в
[`prometheus/prometheus.yml`](../prometheus/prometheus.yml): задания
`svc-sso`, `svc-chat`, `svc-feed`, `svc-profile`, `svc-media` и `prometheus`,
интервал сбора и оценки правил 15 секунд. Prometheus хранит данные в томе
`prometheus_data`, Alertmanager — в `alertmanager_data`, Grafana — в
`grafana_data`.

## Общие метрики (все сервисы)

### Runtime и процесс

- `go_*` — горутины, память, GC, потоки (`GoCollector`);
- `process_*` — CPU, RSS, открытые дескрипторы (`ProcessCollector`);
- `build_info{service, version}` — gauge со значением `1`.

### HTTP

Middleware `Metrics` стоит сразу после `Recovery` в стеке middleware каждого
HTTP-маршрута.

- `http_requests_total{method, route, status}` — counter;
- `http_request_duration_seconds{method, route}` — histogram (бакеты
  Prometheus по умолчанию);
- `http_in_flight_requests` — gauge;
- `http_panics_recovered_total` — counter (увеличивается в `Recovery`).

`route` — шаблон маршрута из `http.ServeMux` без метода (например,
`/posts/{postId}`, `/login`), для несовпавших путей — `unmatched`. Сырые пути,
query string и идентификаторы в метки не попадают. Если обработчик
паникует, `Metrics` фиксирует статус `500` и пробрасывает панику дальше в
`Recovery`.

В `svc-chat` долгоживущее WebSocket-соединение `GET /connect` не учитывается
в HTTP-метриках (его длительность не попадает в гистограмму); для него есть
отдельные метрики `chat_ws_*`.

### PostgreSQL (`pgxpool`)

Коллектор прикрепляется к пулу при старте сервиса (`RegisterDBPool`) и читает
`pgxpool.Stat()` при каждом scrape:

- `pgxpool_acquired_conns`, `pgxpool_idle_conns`, `pgxpool_max_conns`,
  `pgxpool_total_conns` — gauge;
- `pgxpool_acquire_duration_seconds_total`, `pgxpool_empty_acquire_total`,
  `pgxpool_canceled_acquire_total`, `pgxpool_new_conns_total` — counter.

### gRPC

Серверные вызовы (`svc-sso`, `svc-profile`, интерцептор `GRPCUnaryLogger`):

- `grpc_server_handled_total{method, code}` — counter;
- `grpc_server_handling_seconds{method}` — histogram;
- `grpc_server_inflight_requests` — gauge.

Клиентские вызовы (`svc-profile` → `svc-sso`, `svc-feed` и `svc-chat` →
`svc-profile`, unary-интерцептор `GRPCUnaryClientInterceptor`):

- `grpc_client_requests_total{target, method, code}` — counter;
- `grpc_client_request_duration_seconds{target, method}` — histogram.

`method` — полное имя метода без ведущего `/` (например,
`profile.ProfileService/GetUsersByIDs`), `target` — имя зависимости (`sso`,
`profile`), `code` — канонический gRPC-код (`OK`, `NotFound`, ...).

### Rate limiting (все сервисы)

- `rate_limit_rejected_total{scope, class}` — counter отказов `429`
  (`scope`: `user`, `ip`, `auth_login`; `class`: `read`, `write`, `content`,
  `heavy`, `public_read`, `auth_login_ip`, `auth_login_key`,
  `auth_register_ip`, `auth_refresh_ip`);
- `rate_limit_store_errors_total{store, operation}` — counter ошибок
  хранилища лимитера (`store="redis"`, `operation="allow"`); при ошибке
  запрос пропускается (fail-open) и пишется warn `rate_limit_store_error`.

Подробнее контракт и классы — в [`rate-limiting.md`](rate-limiting.md).

### Redis (`svc-sso`, `svc-chat`, `svc-feed`, `svc-profile`, `svc-media`)

Хук `go-redis` (`NewRedisHook`) инструментирует одиночные команды и пайплайны;
`redis.Nil` ошибкой не считается:

- `redis_commands_total{cmd}` — counter;
- `redis_command_duration_seconds{cmd}` — histogram;
- `redis_errors_total{cmd}` — counter.

### Kafka (`segmentio/kafka-go`)

Продюсеры (`svc-sso`, `svc-profile`):

- `kafka_messages_produced_total{topic, result}` — counter (`ok`/`error`);
- `kafka_produce_duration_seconds{topic}` — histogram.

Консьюмеры (`svc-profile`, `svc-feed`, `svc-chat`):

- `kafka_messages_consumed_total{topic, result}` — counter
  (`ok`/`poison`/`error`);
- `kafka_consume_duration_seconds{topic}` — histogram;
- `kafka_fetch_errors_total{topic}` — counter;
- `kafka_commit_errors_total{topic}` — counter.

### Outbox (`svc-sso`, `svc-profile`)

- `outbox_published_total` — counter (событие отправлено и отмечено
  опубликованным);
- `outbox_publish_failed_total` — counter (неудачная попытка публикации);
- `outbox_fetch_errors_total` — counter (ошибка выборки из outbox);
- `outbox_batch_size` — histogram размера выборки за один poll;
- `outbox_pending_events` — gauge, вычисляется запросом к БД при scrape;
- `outbox_oldest_pending_age_seconds` — gauge, возраст самого старого
  неопубликованного события в секундах.

### S3 / MinIO (`svc-profile`, `svc-media`)

- `s3_operations_total{op, result}` — counter (`op`: `put`, `delete`, `open`;
  `result`: `ok`, `error`);
- `s3_operation_duration_seconds{op}` — histogram.

### Кэш `user_info` (`svc-feed`, `svc-chat`)

- `user_info_cache_lookups_total{result}` — counter по записям
  (`hit`, `miss`, `error` — ошибка пайплайна);
- `user_info_cache_updates_total{result}` — counter (`ok`, `error`).

### HTTP-вызовы к `svc-media` (`svc-feed`, `svc-chat`)

- `dependency_requests_total{service, op, result}` — counter
  (`service="media"`, `op`: `attach`, `detach`, `get_many`, а в `svc-chat`
  также `link`, `open`; `result`: `ok`, `error`, `timeout`, `canceled`);
- `dependency_request_duration_seconds{service, op}` — histogram.

## Метрики сервисов

### `svc-sso`

- `sso_auth_attempts_total{action, result}` — попытки аутентификации:
  - `action`: `login`, `refresh`, `register`;
  - `result`: `ok`, `invalid_credentials`, `invalid_request`, `invalid_token`,
    `token_reuse`, `login_exists`, `error`.
- `sso_password_hash_duration_seconds{op}` — histogram bcrypt
  (`op`: `hash`, `verify`).

### `svc-profile`

- `profile_updates_total` — успешные обновления профиля (`PUT /me`);
- `profile_photo_uploads_total{result}` — попытки загрузки фото
  (`result`: `ok`, `too_large`, `unsupported_type`, `invalid_image`,
  `image_too_large`, `invalid_request`, `external_service`, `error`);
- `profile_avatar_generation_duration_seconds` — histogram генерации аватара;
- `profile_avatar_generation_errors_total` — ошибки генерации аватара.

### `svc-feed`

- `feed_posts_created_total` — созданные посты;
- `feed_comments_created_total` — созданные комментарии;
- `feed_likes_total{action}` — `like` / `unlike`;
- `feed_follows_total{action}` — `follow` / `unfollow`.

### `svc-chat`

- `chat_messages_created_total{kind}` — созданные сообщения
  (`kind`: `text`, `media`);
- `chat_messages_forwarded_total` — созданные пересланные сообщения;
- `chat_ws_connections_active` — gauge активных WebSocket-соединений на
  инстансе;
- `chat_ws_connections_total{result}` — события соединений:
  `opened`, `closed`, `upgrade_failed`, `limit_rejected`;
- `chat_ws_slow_clients_disconnected_total` — клиенты, отключённые из-за
  переполненного буфера отправки;
- `chat_ws_events_published_total{type, result}` — публикация событий в
  Redis Pub/Sub (`type`: тип события, `result`: `ok`/`error`);
- `chat_ws_publish_duration_seconds` — histogram времени публикации;
- `chat_ws_events_received_total{result}` — события, полученные из Redis
  Pub/Sub (`ok`/`error`).

### `svc-media`

- `media_uploads_total{purpose, kind, result}` — попытки загрузки
  (`purpose`: `post`, `chat`; `kind`: `image`, `document`, для ошибок до
  определения типа — `unknown`; `result`: `ok`, `too_large`,
  `unsupported_type`, `invalid_image`, `image_too_large`, `invalid_request`,
  `storage`, `forbidden`, `conflict`, `canceled`, `timeout`, `error`);
- `media_upload_bytes{purpose, kind}` — histogram размера успешно
  загруженных файлов;
- `media_image_processing_duration_seconds{purpose}` — histogram обработки
  изображения;
- `media_image_processing_errors_total{purpose, reason}` — ошибки обработки
  изображений (`reason`: `invalid_image`, `image_too_large`,
  `unsupported_type`, `invalid_request`, `error`);
- `media_processing_in_flight` — gauge загрузок, занимающих слот обработки;
- `media_processing_queue_wait_seconds{purpose}` — histogram ожидания слота
  (`MaxConcurrentJobs`);
- `media_cleanup_runs_total{result}` — прогоны очистки (`ok`/`error`);
- `media_cleanup_deleted_total` — удалённые записи медиа;
- `media_cleanup_duration_seconds` — histogram длительности очистки.

## Правила именования и кардинальности

- суффикс `_total` только у counter, единицы измерения (`_seconds`, `_bytes`)
  входят в имя, gauge — без суффикса;
- метки только с низкой кардинальностью: метод, шаблон маршрута, код ответа,
  `purpose`, `kind`, `result`, `reason`, `topic`; не используйте `user_id`,
  `chat_id`, логины, сырые URL, тексты ошибок;
- `result` и `reason` — значения из фиксированного набора, а не произвольные
  строки;
- новые метрики добавляются в `internal/observability/metrics` с helper-
  функцией и регистрируются в `init()`.

## Grafana

### Доступ и учётные данные

- В локальном стеке (`make up`): `http://127.0.0.1:3000`.
- Логин и пароль администратора задаются в корневом `.env` переменными
  `GRAFANA_ADMIN_USER` и `GRAFANA_ADMIN_PASSWORD`. В `.env.example` значения
  по умолчанию: `admin` / `change_me_grafana_admin`. Если переменные не заданы,
  compose использует те же значения. Для общего окружения пароль нужно сменить.
- В Grafana отключены регистрация пользователей, анонимный доступ, аналитика
  и проверка обновлений.

### Provisioning

Конфигурация Grafana хранится в репозитории и монтируется read-only:

- [`grafana/provisioning/datasources/prometheus.yml`](../grafana/provisioning/datasources/prometheus.yml)
  — datasource `Prometheus` с фиксированным `uid: prometheus` и адресом
  `http://prometheus:9090` (интервал `15s` совпадает со scrape);
- [`grafana/provisioning/datasources/alertmanager.yml`](../grafana/provisioning/datasources/alertmanager.yml)
  — datasource `Alertmanager` (`uid: alertmanager`, `http://alertmanager:9093`)
  для просмотра активных алертов и silences во вкладке Alerting в Grafana;
- [`grafana/provisioning/dashboards/dashboards.yml`](../grafana/provisioning/dashboards/dashboards.yml)
  — провайдер дашбордов: папка `iNet`, файлы из `/var/lib/grafana/dashboards`,
  обновление каждые 30 секунд, удаление и редактирование через UI отключены
  (`disableDeletion: true`, `allowUiUpdates: false`);
- [`grafana/dashboards`](../grafana/dashboards) — JSON-дашборды, смонтированные
  в `/var/lib/grafana/dashboards:ro`.

Дашборды редактируются как JSON в репозитории; Grafana подхватывает изменения
в течение 30 секунд или после `docker compose restart grafana`. Стартовая
страница — `inet-overview.json`.

### Дашборды

В дашбордах сервисов (`inet-overview`, `inet-dependencies`, `inet-chat`,
`inet-media`) есть переменная `Service` (`$service`): мультивыбор из
`label_values(build_info, service)` со значением `All` по умолчанию
(`svc-sso|svc-chat|svc-feed|svc-profile|svc-media`). Панели фильтруются по
`job=~"$service"`; панели, для которых у выбранных сервисов нет метрик,
остаются пустыми. В `inet-loadtest` вместо неё переменная `Load profile`
(`load_profile`: `smoke`, `average`, `stress`) — метрики k6 приходят через
remote write с префиксом `k6_`.

| UID | Название | Содержимое |
| --- | --- | --- |
| `inet-overview` | iNet Overview | Доступность целей, `build_info`, HTTP RED (RPS, 5xx/429, p95/p99, in-flight, статусы, паники), gRPC server/client, Go runtime и процесс |
| `inet-dependencies` | iNet Dependencies & Queues | PostgreSQL `pgxpool_*`, Redis, Kafka, outbox и его лаг, S3/MinIO, кэш `user_info`, HTTP-зависимость от `svc-media` |
| `inet-chat` | iNet Chat & WebSocket | Активные WebSocket-соединения и события, публикация/получение через Redis Pub/Sub, медленные клиенты, сообщения, HTTP-маршруты чатов |
| `inet-media` | iNet Media & Profile | Загрузки и ошибки медиа, размеры файлов, очередь и обработка изображений, очистка медиа, обновления профиля и генерация аватаров |
| `inet-loadtest` | iNet Load Test (k6) | Нагрузочные прогоны k6: VU, RPS и p95 по сервисам/действиям, пользовательские операции, созданные сущности, WebSocket-доставка и ошибки |

Правила алертов оцениваются в Prometheus, а не в Grafana; Grafana только
отображает состояние Alertmanager через datasource `Alertmanager`.

## Алерты

Схема: **Prometheus (alerting rules) → Alertmanager → Telegram**. Код
Go-сервисов для алертов не меняется — используются уже экспортируемые метрики.

### Файлы

- [`prometheus/rules/platform.yml`](../prometheus/rules/platform.yml) —
  доступность сервисов, HTTP и gRPC;
- [`prometheus/rules/dependencies.yml`](../prometheus/rules/dependencies.yml) —
  PostgreSQL, Redis, Kafka, outbox;
- [`prometheus/rules/services.yml`](../prometheus/rules/services.yml) —
  WebSocket-события чата, медиа, очистка, вход в `svc-sso`;
- [`prometheus/tests`](../prometheus/tests) — юнит-тесты правил для
  `promtool test rules`;
- [`alertmanager/alertmanager.yml`](../alertmanager/alertmanager.yml) —
  маршрутизация, inhibition и Telegram-receiver;
- [`alertmanager/templates/telegram.tmpl`](../alertmanager/templates/telegram.tmpl)
  — HTML-шаблон сообщения (firing/resolved, алерт, severity, job, summary,
  description, время начала);
- [`alertmanager/entrypoint.sh`](../alertmanager/entrypoint.sh) — перед стартом
  раскладывает `TELEGRAM_BOT_TOKEN` и `TELEGRAM_CHAT_ID` из окружения в файлы
  `/tmp/alertmanager-secrets/*`, которые читает Alertmanager
  (`bot_token_file` / `chat_id_file`), чтобы секреты не попадали в конфиг в Git.

### Telegram

1. Создайте бота через `@BotFather` и получите токен.
2. Узнайте `chat_id` (личный чат или группа, куда добавлен бот).
3. Пропишите в корневой `.env`:

   ```dotenv
   TELEGRAM_BOT_TOKEN=<токен бота>
   TELEGRAM_CHAT_ID=<chat id>
   ```

4. Пересоздайте контейнер Alertmanager, чтобы он получил новые переменные
   окружения:

   ```bash
   docker compose up -d --force-recreate alertmanager
   ```

Пока в `.env` стоят placeholder-значения из `.env.example`
(`000000000:replace_me`, `0`), Alertmanager запускается и алерты видны в UI,
но Telegram-уведомления не доставляются. Для общего окружения используйте
отдельного бота и не коммитьте `.env`.

### Маршрутизация

- `group_by: ["alertname", "job"]`, `group_wait: 30s`,
  `group_interval: 5m`;
- `warning` — `repeat_interval: 4h`, `critical` — `1h`;
- `send_resolved: true` — при восстановлении приходит отдельное сообщение
  `✅ RESOLVED`;
- inhibition: при активном `ServiceDown` для `job` подавляются `warning`-алерты
  этого же сервиса.

### Правила

Пороги стартовые; при необходимости меняются в `prometheus/rules/*.yml`.
У правил с отношением ошибок есть порог минимального трафика, чтобы не
срабатывать на единичных запросах.

| Алерт | Severity | for | Условие |
| --- | --- | --- | --- |
| `ServiceDown` | critical | 1m | `up{job=~"svc-.*"} == 0` |
| `HighHTTP5xxRate` | warning | 2m | доля 5xx > 5% при трафике > 0.2 req/s (окно 5m) |
| `HighHTTP429Rate` | warning | 5m | доля 429 > 20% при трафике > 0.2 req/s (окно 5m) |
| `HighHTTPLatencyP95` | warning | 5m | p95 HTTP > 1 c для `sso/chat/feed/profile` (окно 5m) |
| `HighGRPCServerErrorRate` | warning | 5m | доля серверных ошибок gRPC > 5% при трафике > 0.2 req/s |
| `HighGRPCClientErrorRate` | warning | 5m | доля ошибок исходящих gRPC > 5% при трафике > 0.2 req/s |
| `PGXPoolSaturated` | warning | 10m | `acquired/max` > 85% |
| `PGXEmptyAcquireRate` | warning | 10m | `rate(pgxpool_empty_acquire_total[5m])` > 0.05/с |
| `RedisErrorRatio` | warning | 5m | доля ошибок Redis > 1% при трафике > 0.2 команд/с |
| `KafkaProduceErrors` | warning | 1m | рост `kafka_messages_produced_total{result="error"}` за 5m |
| `KafkaConsumeErrors` | warning | 1m | рост `kafka_messages_consumed_total{result="error"}` за 5m |
| `KafkaPoisonMessages` | warning | 5m | рост `result="poison"` за 15m |
| `KafkaFetchCommitErrors` | warning | 1m | рост ошибок fetch или commit offset за 5m |
| `OutboxLagHigh` | warning | 5m | возраст старейшего outbox-события > 60 c |
| `OutboxLagCritical` | critical | 2m | возраст старейшего outbox-события > 300 c |
| `OutboxPublishFailures` | warning | 1m | рост `outbox_publish_failed_total` или `outbox_fetch_errors_total` за 5m |
| `ChatWSEventPublishErrors` | warning | 1m | рост ошибок публикации WS-событий в Redis за 5m |
| `ChatWSSlowClients` | warning | 2m | рост отключений медленных WS-клиентов за 10m |
| `MediaUploadErrorRatio` | warning | 10m | доля ошибок загрузки > 10% при трафике > 0.01 загрузок/с (окно 10m) |
| `MediaQueueWaitHigh` | warning | 10m | p95 ожидания слота обработки > 5 c (окно 10m) |
| `MediaImageProcessingErrors` | warning | 5m | рост ошибок обработки изображений за 10m |
| `MediaCleanupFailed` | warning | 5m | рост `media_cleanup_runs_total{result="error"}` за 1h |
| `SSOAuthFailureRatio` | warning | 10m | доля неуспешных login > 50% при трафике > 0.05 login/s (окно 10m) |

### Изменение и проверка правил

- Проверить конфиг Prometheus, правила (включая юнит-тесты `promtool test
  rules`) и конфиг Alertmanager:

  ```bash
  make check-alerts
  ```

- После изменения `prometheus/rules/*.yml` или `prometheus/prometheus.yml`
  перезапустите Prometheus (`docker compose ... restart prometheus`), после
  изменения `alertmanager/alertmanager.yml` или шаблонов — Alertmanager.
- В локальном стеке:
  - `http://127.0.0.1:9090/alerts` и `/api/v1/rules` — состояние правил в
    Prometheus;
  - `http://127.0.0.1:9093` — Alertmanager UI (активные алерты, silences);
  - `http://127.0.0.1:3000/alerting/list` — Grafana Alerting с datasource
    `Alertmanager`.
- Быстрая проверка срабатывания: остановить сервис, например
  `docker compose stop media-app`, через 1–2 минуты
  `ServiceDown{job="svc-media"}` должен перейти в firing (и прийти в Telegram,
  если настроены токен и chat id), после `start media-app` — в resolved.
- Ручная отправка тестового алерта в Alertmanager:

  ```bash
  curl -X POST http://127.0.0.1:9093/api/v2/alerts \
    -H 'Content-Type: application/json' \
    -d '[{"labels":{"alertname":"TestAlert","severity":"warning","job":"svc-media"},"annotations":{"summary":"Тест","description":"Проверка Telegram"}}]'
  ```

## Проверка

В локальном стеке (`make up`):

```bash
curl http://127.0.0.1:9101/metrics   # svc-sso
curl http://127.0.0.1:9090/api/v1/targets  # состояние scrape-целей Prometheus
curl http://127.0.0.1:9090/api/v1/rules    # правила алертов Prometheus
curl http://127.0.0.1:9093/-/ready         # Alertmanager
curl http://127.0.0.1:3000/api/health      # Grafana
curl -u admin:change_me_grafana_admin 'http://127.0.0.1:3000/api/search?type=dash-db'  # дашборды Grafana
make check-alerts                          # promtool + amtool
```

Для проверки изнутри Docker-сети без публикации портов можно использовать
`docker compose exec prometheus wget -qO- http://localhost:9090/-/ready`.
