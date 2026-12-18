# Нагрузочное тестирование iNet (k6)

Сценарии [k6](https://k6.io/) имитируют поведение пользователей iNet через
nginx (`BASE_URL`, по умолчанию `http://localhost`): вход, ленту, лайки,
комментарии, посты с фото, профили, подписки, личные/групповые чаты и
WebSocket-доставку. Тот же сценарий можно направить на удалённый test-стенд,
указав `--base-url http://host:port` (в bash) или `-BaseUrl http://host:port`
(в PowerShell) — см. раздел «Удалённый test-стенд». Node.js не требуется —
достаточно одного бинарника `k6` (v2.x).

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
- Docker Compose и bash либо PowerShell для скриптов `load/run.sh` /
  `load/run.ps1`. Для рекомендуемого изолированного сценария стек можно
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
make load-stack-up       # остановить локальный стек (данные сохраняются), поднять i-load + миграции
./load/run.sh seed       # обязательно после load-stack-up: у load-стека пустые БД
./load/run.sh smoke      # быстрая проверка: логин, лента, лайк, чат, профиль
./load/run.sh average    # средняя нагрузка + метрики в Prometheus
./load/run.sh stress     # максимальная нагрузка + метрики в Prometheus (отдельно от average)
make load-stack-down     # удалить контейнеры и volumes i-load (только load-данные)
make up                  # вернуть локальный стек с прежними данными
```

В PowerShell те же действия выполняются через `.\load\run.ps1 seed`, `smoke`,
`average` и `stress`; запуск k6 вынесен в `load/run.sh` (bash) и
`load/run.ps1` (PowerShell), а `Makefile` отвечает только за Docker Compose и
служебные команды.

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
  Grafana — `127.0.0.1:3000`. Через `docker-compose.loadtest.yaml` подняты
  только IP-зависимые auth-лимиты `svc-sso`; per-user бизнес-лимиты и
  `WSCONNS_PER_USER` остаются штатными (подробнее — в разделе «Лимиты и
  `docker-compose.loadtest.yaml`»). Дашборд `iNet Load Test (k6)` — в Grafana
  (`http://localhost:3000`) в папке `iNet`.
- После `load-stack-up` обязательно выполните `./load/run.sh seed` (в
  PowerShell — `.\load\run.ps1 seed`): в новом стеке пустые БД, а старый
  `load/data/latest.json` от локального стека не подойдёт (логины вернут
  `401`). Повторный `load-stack-up` без `load-stack-down` поднимает
  существующий load-стек с уже накопленными данными; для чистого прогона
  сначала выполните `make load-stack-down`.

## Быстрый старт на текущем локальном стеке (без изоляции)

Если нужно прогнать сценарии прямо на запущенном локальном стеке
(сгенерированные данные останутся в его volumes):

```bash
make load-up             # поднять IP-auth лимиты sso (per-user лимиты остаются штатными)
./load/run.sh seed       # создать пул пользователей, постов и чатов
./load/run.sh smoke      # быстрая проверка: логин, лента, лайк, чат, профиль
./load/run.sh average    # средняя нагрузка + метрики в Prometheus
./load/run.sh stress     # максимальная нагрузка + метрики в Prometheus
make load-restore        # вернуть штатные лимиты
```

Скрипты для `average`/`stress` по умолчанию отправляют метрики в Prometheus
remote write (`http://localhost:9090/api/v1/write`). Отключить запись можно
флагом `--no-metrics` (в PowerShell — `-NoMetrics`), а указать другой адрес —
через `--prometheus-url` / `-PrometheusUrl`.

Без `-o experimental-prometheus-rw` сценарии тоже работают — отчёт остаётся в
консоли и в `load/results/`. Для live-просмотра без Prometheus можно задать
`K6_WEB_DASHBOARD=true`.

При ручном запуске `k6 run -o experimental-prometheus-rw ...` учтите, что k6
по умолчанию отправляет у Trend-метрик только p99; чтобы в Grafana были p95 и
p99, задайте `K6_PROMETHEUS_RW_TREND_STATS=avg,min,med,max,p(95),p(99)` и при
необходимости `K6_PROMETHEUS_RW_SERVER_URL=http://localhost:9090/api/v1/write`
(скрипты `load/run.sh` и `load/run.ps1` выставляют эти переменные на время
запуска k6 автоматически).

## Удалённый test-стенд

Сценарии не привязаны к Docker: все HTTP- и WebSocket-запросы идут на
`BASE_URL` (по умолчанию `http://localhost`), а WS-адрес получается заменой
`http` на `ws`. k6 запускается на локальной машине (или в CI), а не внутри
compose. Для стенда по HTTP команды в bash выглядят так:

```bash
./load/run.sh seed --base-url http://192.168.1.10:8080 --users 30 --run-id test01
./load/run.sh smoke --base-url http://192.168.1.10:8080 --seed-id test01
./load/run.sh average --base-url http://192.168.1.10:8080 --seed-id test01 \
    --no-metrics --vus 10 --duration 5m
```

В PowerShell:

```powershell
.\load\run.ps1 seed -BaseUrl http://192.168.1.10:8080 -Users 30 -RunId test01
.\load\run.ps1 smoke -BaseUrl http://192.168.1.10:8080 -SeedId test01
.\load\run.ps1 average -BaseUrl http://192.168.1.10:8080 -SeedId test01 `
    -NoMetrics -Vus 10 -Duration 5m
```

Оба скрипта — равнозначные обёртки над `k6 run`: `load/run.sh` для
bash/Git Bash/macOS/Linux и `load/run.ps1` для PowerShell (Windows PowerShell
5.1 и PowerShell 7). Они сами переходят в корень репозитория, поэтому пути к
seed-пулу и отчётам всегда корректны; примеры команд даны для запуска из
корня.

Для полного `stress.js` нужен пул на 300 пользователей (`--users 300` /
`-Users 300`, значение по умолчанию). Флаг `--no-metrics` / `-NoMetrics`
отключает запись k6-метрик в Prometheus для `average`/`stress`; при
необходимости `--prometheus-url` / `-PrometheusUrl` указывает доступный
Prometheus с remote-write receiver.

Параметры скриптов:

| bash (`run.sh`) | PowerShell (`run.ps1`) | По умолчанию | Назначение |
| --- | --- | --- | --- |
| `--base-url URL` | `-BaseUrl URL` | `$BASE_URL` или `http://localhost` | корень стенда |
| `--users N` | `-Users N` | `$SEED_USERS` или `300` | число пользователей для `seed` |
| `--run-id ID` | `-RunId ID` | случайный | идентификатор пула для `seed`; сохраняется в логинах `lt_<RUN_ID>_<n>` |
| `--seed-id ID` | `-SeedId ID` | пусто (`latest.json`) | какой пул читают сценарии; на удалённом стенде указывайте явно |
| `--vus N` | `-Vus N` | значение сценария | число VU для `smoke`/`average` |
| `--duration D` | `-Duration D` | значение сценария | длительность `smoke`/`average` |
| `--no-metrics` | `-NoMetrics` | включены для `average`/`stress` | отключить remote write |
| `--prometheus-url URL` | `-PrometheusUrl URL` | `$K6_PROMETHEUS_RW_SERVER_URL` или `http://localhost:9090/api/v1/write` | URL Prometheus remote write |
| `-- <args...>` | `-ExtraArgs "<args>"` | пусто | дополнительные флаги k6, например `-e MAX_VUS=50 -e WS_PAIRS=3` |
| `-h`, `--help` | `-Help` | — | справка |

Переменные окружения `K6` (путь к бинарнику k6), `BASE_URL`, `SEED_USERS` и
`K6_PROMETHEUS_RW_SERVER_URL` используются как значения по умолчанию, если
соответствующий параметр не передан.

При ручном запуске без скриптов нужные параметры также передаются через `-e`:

```bash
k6 run -e BASE_URL=http://192.168.1.10:8080 -e SEED_ID=test01 \
  -e VUS=10 -e DURATION=5m load/scenarios/average.js
```

Требования к удалённому стенду и ограничения:

- `BASE_URL` должен быть корнем стенда с явной схемой (`http://host:port` или
  `https://host`); путь, параметры и якорь не поддерживаются, поскольку
  сценарии обращаются к `/api/*`, `/ws/` и `/media/*`. Для HTTPS WebSocket
  автоматически использует `wss://`; сертификат должен быть доверенным на
  машине, откуда запускается k6. Для HTTP трафик (включая пароли и токены)
  не шифруется, поэтому стенд должен быть доступен только по доверенной
  сети/firewall, а seed создаёт только синтетических пользователей.
- На стенде должны быть применены миграции, работать БД, Redis, Kafka и
  S3/MinIO, а nginx/ingress — проксировать `/api/*`, `/ws/` (с WebSocket
  upgrade) и `/media/*`, а также принимать `POST /api/sso/register` для seed.
- На время прогона поднимите на стенде только IP-зависимые auth-лимиты
  `svc-sso` (как в `docker-compose.loadtest.yaml`): `RATE_LIMIT_AUTH_LOGIN_IP_*`,
  `RATE_LIMIT_AUTH_REGISTER_IP_*`, `RATE_LIMIT_AUTH_REFRESH_IP_*` — например,
  `60000` запросов в минуту и burst `2000`. Все VU и seed приходят с одного
  IP машины с k6: со штатными значениями seed упрётся в регистрацию (20/мин,
  burst 5), а одновременный логин/refresh VU — в IP-лимиты. Per-user лимиты
  (`read`/`write`/`content`/`heavy`/`public_read`), `auth_login_key` и
  `WSCONNS_PER_USER` не меняйте — сценарии проверяют их штатную конфигурацию.
  После прогона верните значения стенда обратно; если доступ к стенду
  ограничен firewall/allowlist, разрешите IP машины с k6.
- `./load/run.sh seed` (или `.\load\run.ps1 seed`) создаёт пул на указанном
  `BASE_URL` и сохраняет его локально в `load/data/seed-<RUN_ID>.json` и
  `load/data/latest.json`. Сценарии должны запускаться с тем же `BASE_URL` и
  `--seed-id <RUN_ID>` / `-SeedId <RUN_ID>`: пул от другого стенда или
  локального стека не подойдёт (логины вернут `401`). `latest.json`
  перезаписывается каждым seed, поэтому для удалённых прогонов указывайте
  seed id явно, чтобы не перепутать пулы.
- Автоматической очистки данных на удалённом стенде нет: seed добавляет
  пользователей, посты, чаты и медиа. Используйте выделенный test-стенд или
  уникальный `RUN_ID` для каждого прогона; на общем стенде согласуйте окно
  прогона и способ сброса данных.
- Серверные метрики (rate limiting, latency и т.п.) находятся в
  Prometheus/Grafana удалённого стенда. Сценарии `average`/`stress` по
  умолчанию отправляют k6-метрики на локальный
  `http://localhost:9090/api/v1/write`; для удалённого прогона либо отключите
  запись флагом `--no-metrics` / `-NoMetrics`, либо укажите доступный
  Prometheus с remote-write receiver через `--prometheus-url` /
  `-PrometheusUrl` (или `K6_PROMETHEUS_RW_SERVER_URL`). Не открывайте
  remote-write endpoint в публичную сеть. Дашборд `inet-loadtest` показывает
  только те метрики, которые есть в выбранном Prometheus.
- Текстовый и JSON-отчёты в `load/results/` содержат `base_url` и
  `seed_run_id` в `config`, чтобы отличать прогоны разных стендов.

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

Скрипты `load/run.sh seed` / `load/run.ps1 seed` по умолчанию создают 300
пользователей (`--users` / `-Users`, либо переменная `SEED_USERS`). Для
быстрой проверки `smoke`/`average` достаточно 30 пользователей:
`./load/run.sh seed --users 30` или `.\load\run.ps1 seed -Users 30`. Учтите,
что пул должен быть не меньше числа VU сценария — иначе сценарий завершится
ошибкой при старте.

`seed` регистрирует пользователей через `POST /api/sso/register`, поэтому
запускайте его на стеке с поднятым override (`load-stack-up`/`load-up`) или
на удалённом стенде с поднятыми IP-auth-лимитами `svc-sso` (см. раздел
«Удалённый test-стенд»): на штатном локальном стеке регистрация упрётся в
`RATE_LIMIT_AUTH_REGISTER_IP_*` (20/мин, burst 5).

Сценарии по умолчанию читают `load/data/latest.json`; другой пул можно выбрать
через `--seed-id <RUN_ID>` / `-SeedId <RUN_ID>` (или `-e SEED_ID=<RUN_ID>` при
ручном запуске k6). В изолированном load-стеке после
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
(`load/run.sh seed` / `load/run.ps1 seed` по умолчанию создают 300). Если пул
меньше, `stress.js` останавливается с ошибкой и подсказкой, как пересоздать
пул; для больших прогонов увеличьте число пользователей seed (`--users` /
`-Users`) и `MAX_VUS` (через `-- -e MAX_VUS=...` / `-ExtraArgs "-e MAX_VUS=..."`)
вместе.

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
  требуют `K6_PROMETHEUS_RW_TREND_STATS` (см. выше; скрипты запуска уже
  задают его на время прогона).

## Полезные замечания

- `average.js` и `stress.js` не стоит запускать одновременно: они делят
  ресурсы Docker-стека и испортят замеры. Запускайте по очереди.
- Скрипты `load/run.sh` / `load/run.ps1` сами переходят в корень репозитория,
  поэтому `load/data/` и `load/results/` всегда создаются в правильных местах.
  При ручном запуске `k6 run ...` без скриптов запускайте его из корня: иначе
  файлы отчётов уйдут в другой каталог (например, `load/load/results/`).
- Логины и пароли тестовых пользователей лежат в `load/data/*.json`; в
  репозиторий они не коммитятся (`.gitignore`).
- `429` в прогоне — признак того, что забыли `make load-stack-up` (или
  `make load-up` при локальном прогоне), не подняли IP-auth-лимиты на
  удалённом стенде либо превысили штатные per-user/WS-лимиты;
  `ws_connect_failures` — то же самое для WebSocket.
- `load/data/latest.json` — пул последнего `seed`. После `load-stack-up` или
  `load-stack-down` он может ссылаться на уже удалённый стек, поэтому после
  поднятия нового стека всегда запускайте `./load/run.sh seed` (или
  `.\load\run.ps1 seed`).
- Метрики в Prometheus не появились: проверьте, что Prometheus пересоздан
  после добавления `--web.enable-remote-write-receiver`
  (`make load-stack-up`/`make load-up`), что не передан `--no-metrics` /
  `-NoMetrics`, и что `K6_PROMETHEUS_RW_SERVER_URL` (по умолчанию
  `http://localhost:9090/api/v1/write`, либо `--prometheus-url` /
  `-PrometheusUrl`) доступен с хоста.
