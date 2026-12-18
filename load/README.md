# Нагрузочное тестирование iNet (k6)

Сценарии [k6](https://k6.io/) имитируют поведение пользователей iNet через
nginx (`http://localhost`): вход, ленту, лайки, комментарии, посты с фото,
профили, подписки, личные/групповые чаты и WebSocket-доставку. Node.js не
требуется — достаточно одного бинарника `k6` (v2.x).

Два независимых режима:

- **`average.js`** — средняя («обычная жизнь») нагрузка: реалистичный микс
  действий, человеческие паузы, мягкие пороги;
- **`stress.js`** — максимальная нагрузка: ступенчатый ramp-up до `MAX_VUS`,
  урезанные паузы, поиск потолка по p95 и ошибкам.

Оба используют один и тот же seed-пул и запускаются отдельно, в любом порядке.

Нагрузка масштабируется числом виртуальных пользователей: **1 VU = 1 уникальный
пользователь из seed-пула** (а не ускорением запросов от одного аккаунта).
Сценарии проверяют, что в пуле достаточно пользователей (`VUS` для
`smoke`/`average`, `MAX_VUS` для `stress`), и падают с понятной ошибкой, если
пул меньше. Поэтому per-user лимиты сервисов в прогонах остаются штатными и
проверяются как в проде.

## Требования

- Установленный `k6` v2.x (`k6 version`). Варианты установки:
  - `choco install k6` из консоли с правами администратора;
  - `winget install k6`;
  - портативный архив `k6-*-windows-amd64.zip` с GitHub Releases, папка с
    `k6.exe` добавлена в `PATH`.
- Docker Compose. Для рекомендуемого изолированного сценария стек можно
  заранее не поднимать — `make load-stack-up` сам остановит локальный стек
  (его volumes сохранятся) и поднимет load-стек.

## Быстрый старт: изолированный load-стек (рекомендуется)

Нагрузочные прогоны лучше запускать не на локальном стеке, а в отдельном
compose-проекте `i-load` со своими volumes. Тогда после прогона достаточно
удалить load-стек вместе с его данными: пользователи, посты, чаты, медиа,
Kafka и метрики Prometheus/Grafana исчезают, а volumes локального стека (`i_*`)
остаются нетронутыми.

Все команды выполняются из корня репозитория.

```bash
make load-stack-up     # остановить локальный стек (данные сохраняются), поднять i-load + миграции
make load-seed         # обязательно после load-stack-up: у load-стека пустые БД
make load-smoke        # быстрая проверка: логин, лента, лайк, чат, профиль
make load-average      # средняя нагрузка + метрики в Prometheus
make load-stress       # максимальная нагрузка + метрики в Prometheus (отдельно от average)
make load-stack-down   # удалить контейнеры и volumes i-load (только load-данные)
make up                # вернуть локальный стек с прежними данными
```

Как это устроено:

- `load-stack-up` останавливает локальный стек (`docker compose -f
  docker-compose.yaml down` без `-v` — volumes сохраняются), затем поднимает
  проект `i-load` из `docker-compose.yaml` + `docker-compose.loadtest.yaml` и
  применяет миграции всех пяти сервисов (повторно —
  `make load-stack-migrate`).
- У проекта `i-load` собственные volumes (`i-load_sso_pgdata`,
  `i-load_minio_data`, `i-load_prometheus_data` и т.д.). `make load-stack-down`
  выполняет `down -v` для `i-load` и удаляет только load-данные; volumes
  локального стека `i_*` не затрагиваются.
- Фиксированные `container_name` не конфликтуют, потому что локальный стек на
  время прогона останавливается.
- В load-стеке nginx занимает порт 80, Prometheus — `127.0.0.1:9090`,
  Grafana — `127.0.0.1:3000`; лимиты rate limiter и WebSocket уже подняты
  через `docker-compose.loadtest.yaml`. Дашборд `iNet Load Test (k6)` —
  в Grafana (`http://localhost:3000`) в папке `iNet`.
- После `load-stack-up` обязательно выполните `make load-seed`: в новом стеке
  пустые БД, а старый `load/data/latest.json` от локального стека не подойдёт
  (логины вернут `401`). Повторный `load-stack-up` без `load-stack-down`
  поднимает существующий load-стек с уже накопленными данными; для чистого
  прогона сначала выполните `make load-stack-down`.

## Быстрый старт на текущем локальном стеке (без изоляции)

Если нужно прогнать сценарии прямо на запущенном локальном стеке
(сгенерированные данные останутся в его volumes):

```bash
make load-up           # поднять IP-auth лимиты sso (per-user лимиты остаются штатными)
make load-seed         # создать пул пользователей, постов и чатов
make load-smoke        # быстрая проверка: логин, лента, лайк, чат, профиль
make load-average      # средняя нагрузка + метрики в Prometheus
make load-stress       # максимальная нагрузка + метрики в Prometheus
make load-restore      # вернуть штатные лимиты
```

Цели `load-average`/`load-stress` отправляют метрики в Prometheus remote
write (`http://localhost:9090/api/v1/write`).

Без `-o experimental-prometheus-rw` сценарии тоже работают — отчёт остаётся в
консоли и в `load/results/`. Для live-просмотра без Prometheus можно задать
`K6_WEB_DASHBOARD=true`.

При ручном запуске `k6 run -o experimental-prometheus-rw ...` учтите, что k6
по умолчанию отправляет у Trend-метрик только p99; чтобы в Grafana были p95 и
p99, задайте `K6_PROMETHEUS_RW_TREND_STATS=avg,min,med,max,p(95),p(99)` и при
необходимости `K6_PROMETHEUS_RW_SERVER_URL=http://localhost:9090/api/v1/write`
(в make-целях `load-average`/`load-stress` это уже экспортировано).

## Сценарии

### `load/seed.js`

Создаёт пул `lt_<RUN_ID>_<n>` (валидные логины ≤ 20 символов), один раз
логинится под каждым пользователем, заполняет профили (ник, био, у каждого
пятого — аватар), создаёт по 1–2 поста (примерно каждый третий с фото),
3–7 случайных подписок, личные чаты по парам пользователей и групповые чаты.
Результат пишется в `load/data/seed-<RUN_ID>.json` и `load/data/latest.json`.

Параметры (`-e ИМЯ=значение`):

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `USERS` | `300` | число пользователей в пуле (минимум 2; 300 покрывает `stress.js` с `MAX_VUS=300`) |
| `RUN_ID` | случайный | идентификатор прогона в логинах; повторный запуск с тем же `RUN_ID` переиспользует существующих пользователей |
| `SEED_LOG_EVERY` | `10` | как часто печатать прогресс |

`make load-seed` передаёт `USERS=$(SEED_USERS)` (по умолчанию `SEED_USERS=300`).
Для быстрой проверки `smoke`/`average` достаточно 30 пользователей:
`SEED_USERS=30 make load-seed`. Учтите, что пул должен быть не меньше числа
VU сценария — иначе сценарий завершится ошибкой при старте.

`seed` регистрирует пользователей через `POST /api/sso/register`, поэтому
запускайте его на стеке с поднятым override (`load-stack-up`/`load-up`):
на штатном локальном стеке регистрация упрётся в `RATE_LIMIT_AUTH_REGISTER_IP_*`
(20/мин, burst 5).

Сценарии по умолчанию читают `load/data/latest.json`; другой пул можно выбрать
через `-e SEED_ID=<RUN_ID>`. В изолированном load-стеке после
`make load-stack-down` пользователи и контент исчезают вместе с volumes
`i-load_*`. В общем локальном стеке каждый новый `RUN_ID` добавляет
пользователей в его базы — данные переживают перезапуск контейнеров; полный
сброс локальных данных: `make down-v && make up && make migrate` (удаляет все
данные, включая не тестовые).

### `load/scenarios/smoke.js`

1–2 VU в течение 30 секунд: логин, чтение ленты, лайк, сообщение в свой чат,
`GET /api/profile/me`. Проверяет, что после seed всё отвечает без ошибок.
Параметры: `VUS` (1), `DURATION` (`30s`), `SLEEP_SECONDS` (2).

### `load/scenarios/average.js` — средняя нагрузка

- `VUS=25`, `DURATION=10m`, паузы со средним `THINK_MEAN=6` с
  (экспоненциальное распределение, обрезанное по краям);
- распределение действий: 55% лента (1–2 страницы + иногда комментарии),
  10% лайк/анлайк, 5% комментарий (часть — ответом), 2% создание поста
  (около 30% с загрузкой фото), 8% профиль/подписки, 20% чаты (список,
  история, отправка текста, иногда вложение);
- `WS_PAIRS=3` пары дополнительно держат WebSocket-соединение (`WS_SESSION_MS=20000`)
  и раз в `WS_INTERVAL_MS=4000` отправляют сообщение в общий чат, замеряя
  `ws_delivery_ms` от HTTP 204 до события `CREATE_MESSAGE` в сокете;
- пороги: `http_req_failed < 1%`, `api_errors < 5`,
  p95 HTTP по сервисам (sso < 1000 мс, profile/feed/chat < 500 мс,
  media < 2000 мс), `ws_delivery_ms p95 < 1000 мс`,
  `ws_connect_failures < 5`.

Параметры: `VUS`, `DURATION`, `THINK_MEAN`, `WS_PAIRS` (`0` отключает
WebSocket-пары), `WS_INTERVAL_MS`, `WS_SESSION_MS`.

### `load/scenarios/stress.js` — максимальная нагрузка

`ramping-vus` до `MAX_VUS=300`:

| Ступень | Длительность | VU |
| --- | --- | --- |
| ramp 1 | `RAMP1=1m` | `STAGE1` = `MAX_VUS / 6` (50) |
| ramp 2 | `RAMP2=2m` | `STAGE2` = `MAX_VUS / 2` (150) |
| ramp 3 | `RAMP3=3m` | `MAX_VUS` (300) |
| плато | `HOLD=3m` | `MAX_VUS` (300) |
| спад | `RAMP_DOWN=1m` | 0 |

Паузы короче (`THINK_MEAN=1.5` с), `WS_PAIRS=10`. Порогов нет намеренно:
сценарий не прерывается и не прячет деградацию, а показывает её в отчёте и
на дашборде (p95, `http_req_failed`, ошибки, WS). Параметры: `MAX_VUS`,
`THINK_MEAN`, `WS_PAIRS`, `WS_INTERVAL_MS`, `WS_SESSION_MS`, `RAMP1`,
`RAMP2`, `RAMP3`, `HOLD`, `RAMP_DOWN`.

Пул должен быть не меньше `MAX_VUS`: при 300 VU нужно 300 пользователей
(`make load-seed` по умолчанию создаёт 300). Если пул меньше, `stress.js`
останавливается с ошибкой и подсказкой, как пересоздать пул; для больших
прогонов увеличьте `SEED_USERS` и `MAX_VUS` вместе.

## Лимиты и `docker-compose.loadtest.yaml`

По умолчанию сервисы лимитируют запросы per-user в Redis token bucket по
классам: `read` 20 rps / burst 40, `write` 2/10, `content` 1/5, `heavy` 1/12;
анонимный редирект на аватар — `public_read` 100/200 на IP; в `svc-sso`
отдельные лимиты на `/login`, `/register`, `/refresh` по IP и паре
`(IP, login)` (от 5 до 120 запросов в минуту), а чат держит не больше
`WSCONNS_PER_USER=10` WebSocket-соединений на пользователя. В прогонах эти
per-user лимиты **не переопределяются**: каждый VU работает под своим
пользователем и с человеческим темпом, поэтому реальные квоты проверяются
как в проде.

`docker-compose.loadtest.yaml` — локальный override поверх
`docker-compose.yaml`, который поднимает только IP-зависимые auth-лимиты
`svc-sso` (`auth_login_ip`, `auth_register_ip`, `auth_refresh_ip`: 60000/мин,
burst 2000). Это нужно потому, что все k6-запросы с локальной машины приходят
в nginx с одного IP: иначе seed (регистрация сотен пользователей) и
одновременный логин 300 VU при старте упираются в IP-лимиты, хотя каждый
пользователь логинится один раз. `auth_login_key` и все бизнес-лимиты остаются
штатными. Штатные `.env` и `docker-compose.yaml` не меняются. В изолированном
сценарии override применяется в проекте `i-load` (`make load-stack-up`),
поэтому локальный стек и его лимиты не затрагиваются. Для прогона на общем
локальном стеке используйте `make load-up` / `make load-restore`. В
prod/preprod (Kubernetes) этот override не используется; когда появятся
nginx-лимиты по IP, локальный override дополнится только их значениями.

Prometheus в `docker-compose.yaml` запускается с
`--web.enable-remote-write-receiver`, чтобы принимать метрики k6. В k6 v2.x
output `experimental-prometheus-rw` помечен как устаревающий (удаление
запланировано в v3), но в v2.4 работает; при обновлении на v3 стоит
перейти на OpenTelemetry output.

## Отчёты и метрики

- Консольный summary k6 + текстовый и JSON-отчёты в
  `load/results/<profile>-<timestamp>.txt|json` (пороги, значения метрик).
- Теги запросов: `service` (`sso`, `profile`, `feed`, `chat`, `media`) и
  `action`; глобальный тег `load_profile` (`smoke`, `average`, `stress`)
  позволяет не смешивать прогоны в Grafana.
- Кастомные метрики: `feed_latency`, `post_create_latency`, `comment_latency`,
  `chat_send_latency`, `photo_upload_latency`, `profile_latency`,
  `ws_delivery_ms`; счётчики `actions`, `posts_created`, `comments_created`,
  `likes`, `messages_sent`, `media_uploads`, `ws_events_received`,
  `ws_messages_sent`, `ws_connect_failures`, `api_errors`.
- В Prometheus метрики k6 лежат с префиксом `k6_` (например,
  `k6_http_req_duration_p95{service="feed"}`, `k6_vus`), дашборд —
  `grafana/dashboards/inet-loadtest.json` (uid `inet-loadtest`). Панели p95
  требуют `K6_PROMETHEUS_RW_TREND_STATS` (см. выше; в make-целях уже задан).

## Полезные замечания

- `average.js` и `stress.js` не стоит запускать одновременно: они делят
  ресурсы Docker-стека и испортят замеры. Запускайте по очереди.
- Все пути к `load/data/` и `load/results/` в `seed.js`/сценариях рассчитаны
  на запуск из корня репозитория (как в make-целях). Если запускать из
  `load/`, файлы отчётов уйдут в `load/load/results/`.
- Логины и пароли тестовых пользователей лежат в `load/data/*.json`; в
  репозиторий они не коммитятся (`.gitignore`).
- `429` в прогоне — признак того, что забыли `make load-stack-up` (или
  `make load-up` при прогоне на локальном стеке) либо превысили поднятые
  лимиты; `ws_connect_failures` — то же самое для WebSocket.
- `load/data/latest.json` — пул последнего `seed`. После `load-stack-up` или
  `load-stack-down` он может ссылаться на уже удалённый стек, поэтому после
  поднятия нового стека всегда запускайте `make load-seed`.
- Метрики в Prometheus не появились: проверьте, что Prometheus пересоздан
  после добавления `--web.enable-remote-write-receiver`
  (`make load-stack-up`/`make load-up`), и что
  `K6_PROMETHEUS_RW_SERVER_URL` (по умолчанию
  `http://localhost:9090/api/v1/write`) доступен с хоста.
