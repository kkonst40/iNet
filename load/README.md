# Нагрузочное тестирование iNet (k6)

Сценарии [k6](https://k6.io/) имитируют поведение пользователей iNet через
nginx: вход, ленту, лайки, комментарии, посты с фото, профили, подписки,
личные/групповые чаты и WebSocket-доставку.

Локальные прогоны идут **по стеку, поднятому в Kubernetes**:

- приложение — `http://localhost:30080` (NodePort `svc/nginx`);
- Prometheus для метрик k6 — `http://localhost:30090/api/v1/write`
  (NodePort `svc/prometheus`, remote-write receiver включён).

Docker Compose (`make up`) остаётся для обычной локальной разработки и
ручной проверки интерфейса, но для load-тестов не используется. Тот же
сценарий можно направить на удалённый test-стенд через `--base-url` /
`--prometheus-url` (см. раздел «Удалённый test-стенд»). Node.js не требуется —
достаточно бинарника `k6` (v2.x).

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

- установленный `k6` v2.x (`k6 version`): `choco install k6`,
  `winget install k6` или портативный архив с GitHub Releases;
- локальный Kubernetes-стек iNet: `kubectl` и кластер (встроенный Kubernetes
  в Docker Desktop либо `kind`);
- bash либо PowerShell для `load/run.sh` / `load/run.ps1`.

Если используется `kind` и порт `30090` ещё не проброшен (кластер создан до
появления load-тестов в K8s), пересоздайте его с актуальным
`k8s/kind-config.yaml` — он пробрасывает `30080` (nginx) и `30090`
(Prometheus). Данные локального K8s-стека при этом удалятся.

## Быстрый старт в Kubernetes

Все команды выполняются из корня репозитория.

```bash
make k8s-kind-cluster   # если кластера ещё нет: kind inet + порты 30080 и 30090
make k8s-kind-up        # собрать/загрузить образы и поднять core-стек в kind
# или для Docker Desktop Kubernetes: make k8s-up

make k8s-load-up        # observability + IP-auth лимиты svc-sso для k6
./load/run.sh seed      # пул пользователей/постов/чатов (обязательно перед сценариями)
./load/run.sh smoke     # быстрая проверка: логин, лента, лайк, чат, профиль
./load/run.sh average   # средняя нагрузка + метрики в Prometheus K8s
./load/run.sh stress    # максимальная нагрузка + метрики в Prometheus K8s

make k8s-load-restore   # вернуть штатные IP-auth лимиты svc-sso
```

В PowerShell: `.\load\run.ps1 seed`, `smoke`, `average`, `stress` (те же
действия и параметры).

После `make k8s-load-up`:

- в namespace `inet` применяется observability-overlay: Prometheus получает
  NodePort `30090`, Grafana и Alertmanager — ClusterIP;
- `Deployment/sso-app` получает только повышенные IP-зависимые auth-лимиты
  (как требовалось для локальных k6-прогонов): `auth_login_ip`, `auth_register_ip`,
  `auth_refresh_ip` — `60000`/мин и burst `2000`. Per-user лимиты,
  `auth_login_key` и `WSCONNS_PER_USER` остаются штатными;
- `make k8s-load-restore` повторно применяет базовый слой приложений с
  обычными лимитами.

Grafana для дашборда `iNet Load Test (k6)` открывается через port-forward:

```bash
make k8s-grafana-port-forward   # http://localhost:3000, папка iNet
```

Проверить Prometheus и приложение напрямую:

- `http://localhost:30090/-/ready` — Prometheus K8s;
- `http://localhost:30080/login` — приложение в K8s;
- `make k8s-status` — pod-ы, service-ы, PVC и Job-ы.

### Данные и сброс K8s-стека

Seed и сценарии пишутся в локальные `load/data/` и `load/results/`, а
пользователи, посты, чаты и медиа создаются в PostgreSQL/MinIO внутри K8s
и переживают перезапуск pod-ов (PVC). Каждый новый `RUN_ID` добавляет данные;
для чистого прогона удалите namespace и поднимите стек заново:

```bash
make k8s-down
make k8s-kind-up        # или make k8s-up для Docker Desktop Kubernetes
make k8s-load-up
./load/run.sh seed
```

После сброса `load/data/latest.json` может ссылаться на удалённый стек —
обязательно выполните `seed` заново (или используйте `--seed-id`).

## Удалённый test-стенд

Сценарии не привязаны к локальному кластеру: все HTTP- и WebSocket-запросы
идут на `BASE_URL`, а WS-адрес получается заменой `http` на `ws`. k6
запускается на локальной машине (или в CI), а не внутри Kubernetes. Для
стенда по HTTP команды в bash выглядят так:

```bash
./load/run.sh seed --base-url http://192.168.1.10:30080 --users 30 --run-id test01
./load/run.sh smoke --base-url http://192.168.1.10:30080 --seed-id test01
./load/run.sh average --base-url http://192.168.1.10:30080 --seed-id test01 \
    --prometheus-url http://192.168.1.10:30090/api/v1/write --vus 10 --duration 5m
```

В PowerShell:

```powershell
.\load\run.ps1 seed -BaseUrl http://192.168.1.10:30080 -Users 30 -RunId test01
.\load\run.ps1 smoke -BaseUrl http://192.168.1.10:30080 -SeedId test01
.\load\run.ps1 average -BaseUrl http://192.168.1.10:30080 -SeedId test01 `
    -PrometheusUrl http://192.168.1.10:30090/api/v1/write -Vus 10 -Duration 5m
```

Оба скрипта — равнозначные обёртки над `k6 run`: `load/run.sh` для
bash/Git Bash/macOS/Linux и `load/run.ps1` для PowerShell (Windows PowerShell
5.1 и PowerShell 7). Они сами переходят в корень репозитория, поэтому пути к
seed-пулу и отчётам всегда корректны.

Для полного `stress.js` нужен пул на 300 пользователей (`--users 300` /
`-Users 300`, значение по умолчанию). Флаг `--no-metrics` / `-NoMetrics`
отключает запись k6-метрик в Prometheus для `average`/`stress`.

Параметры скриптов:

| bash (`run.sh`) | PowerShell (`run.ps1`) | По умолчанию | Назначение |
| --- | --- | --- | --- |
| `--base-url URL` | `-BaseUrl URL` | `$BASE_URL` или `http://localhost:30080` | корень стенда |
| `--users N` | `-Users N` | `$SEED_USERS` или `300` | число пользователей для `seed` |
| `--run-id ID` | `-RunId ID` | случайный | идентификатор пула для `seed`; сохраняется в логинах `lt_<RUN_ID>_<n>` |
| `--seed-id ID` | `-SeedId ID` | пусто (`latest.json`) | какой пул читают сценарии; на удалённом стенде указывайте явно |
| `--vus N` | `-Vus N` | значение сценария | число VU для `smoke`/`average` |
| `--duration D` | `-Duration D` | значение сценария | длительность `smoke`/`average` |
| `--no-metrics` | `-NoMetrics` | включены для `average`/`stress` | отключить remote write |
| `--prometheus-url URL` | `-PrometheusUrl URL` | `$K6_PROMETHEUS_RW_SERVER_URL` или `http://localhost:30090/api/v1/write` | URL Prometheus remote write |
| `-- <args...>` | `-ExtraArgs "<args>"` | пусто | дополнительные флаги k6, например `-e MAX_VUS=50 -e WS_PAIRS=3` |
| `-h`, `--help` | `-Help` | — | справка |

Переменные окружения `K6` (путь к бинарнику k6), `BASE_URL`, `SEED_USERS` и
`K6_PROMETHEUS_RW_SERVER_URL` используются как значения по умолчанию, если
соответствующий параметр не передан.

При ручном запуске без скриптов нужные параметры также передаются через `-e`:

```bash
k6 run -e BASE_URL=http://localhost:30080 -e SEED_ID=test01 \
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
  `svc-sso` (аналогично локальному `k8s/overlays/loadtest`):
  `RATE_LIMIT_AUTH_LOGIN_IP_*`, `RATE_LIMIT_AUTH_REGISTER_IP_*`,
  `RATE_LIMIT_AUTH_REFRESH_IP_*` — например, `60000` запросов в минуту и burst
  `2000`. Все VU и seed приходят с одного IP машины с k6: со штатными
  значениями seed упрётся в регистрацию (20/мин, burst 5), а одновременный
  логин/refresh VU — в IP-лимиты. Per-user лимиты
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
  умолчанию отправляют k6-метрики на `http://localhost:30090/api/v1/write`
  (Prometheus локального K8s-стека); для удалённого прогона укажите доступный
  Prometheus с remote-write receiver через `--prometheus-url` /
  `-PrometheusUrl` (или `K6_PROMETHEUS_RW_SERVER_URL`), либо отключите запись
  флагом `--no-metrics` / `-NoMetrics`. Не открывайте remote-write endpoint в
  публичную сеть. Дашборд `inet-loadtest` показывает только те метрики,
  которые есть в выбранном Prometheus.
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
запускайте его на K8s-стеке с поднятым `make k8s-load-up` (или на удалённом
стенде с поднятыми IP-auth-лимитами `svc-sso`): на штатных лимитах регистрация
упрётся в `RATE_LIMIT_AUTH_REGISTER_IP_*` (20/мин, burst 5).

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

## Лимиты и `k8s/overlays/loadtest`

По умолчанию сервисы лимитируют запросы per-user в Redis token bucket по
классам: `read` 20 rps / burst 40, `write` 2/10, `content` 1/5, `heavy` 1/12;
анонимный редирект на аватар — `public_read` 100/200 на IP; в `svc-sso`
отдельные лимиты на `/login`, `/register`, `/refresh` по IP и паре
`(IP, login)` (от 5 до 120 запросов в минуту), а чат держит не больше
`WSCONNS_PER_USER=10` WebSocket-соединений на пользователя. В прогонах эти
per-user лимиты **не переопределяются**: каждый VU работает под своим
пользователем и с человеческим темпом, поэтому реальные квоты проверяются
как в проде.

K8s-overlay `k8s/overlays/loadtest` наследует `k8s/overlays/observability` и
патчит только `Deployment/sso-app`: поднимает IP-зависимые auth-лимиты
`auth_login_ip`, `auth_register_ip`, `auth_refresh_ip` до `60000`/мин, burst
`2000`. Это нужно потому, что все k6-запросы с локальной машины приходят в
nginx с одного IP: иначе seed (регистрация сотен пользователей) и
одновременный логин 300 VU при старте упираются в IP-лимиты, хотя каждый
пользователь логинится один раз. `auth_login_key`, per-user бизнес-лимиты и
`WSCONNS_PER_USER` остаются штатными. Базовый K8s ConfigMap `sso-config` и
остальные сервисы не меняются; `make k8s-load-restore` повторно применяет
штатный слой приложений.

Prometheus в `k8s/overlays/observability` запускается с
`--web.enable-remote-write-receiver`, чтобы принимать метрики k6, и
публикуется NodePort `30090`. В k6 v2.x output
`experimental-prometheus-rw` помечен как устаревающий (удаление запланировано
в v3), но в v2.4 работает; при обновлении на v3 стоит перейти на
OpenTelemetry output.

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
  требуют `K6_PROMETHEUS_RW_TREND_STATS` (скрипты запуска уже задают его на
  время прогона).

## Полезные замечания

- `average.js` и `stress.js` не стоит запускать одновременно: они делят
  ресурсы K8s-стека и испортят замеры. Запускайте по очереди.
- Скрипты `load/run.sh` / `load/run.ps1` сами переходят в корень репозитория,
  поэтому `load/data/` и `load/results/` всегда создаются в правильных местах.
  При ручном запуске `k6 run ...` без скриптов запускайте его из корня: иначе
  файлы отчётов уйдут в другой каталог (например, `load/load/results/`).
- Логины и пароли тестовых пользователей лежат в `load/data/*.json`; в
  репозиторий они не коммитятся (`.gitignore`).
- `429` в прогоне — признак того, что забыли `make k8s-load-up` (или не
  подняли IP-auth-лимиты на удалённом стенде), либо превысили штатные
  per-user/WS-лимиты; `ws_connect_failures` — то же самое для WebSocket.
- `load/data/latest.json` — пул последнего `seed`. После `make k8s-down`
  (удаления namespace) он ссылается на уже удалённый стек, поэтому после
  поднятия нового стека всегда запускайте `./load/run.sh seed` (или
  `.\load\run.ps1 seed`).
- Метрики в Prometheus не появились: проверьте, что выполнен
  `make k8s-load-up` (Prometheus NodePort `30090` и remote-write receiver),
  не передан `--no-metrics` / `-NoMetrics`, и что
  `K6_PROMETHEUS_RW_SERVER_URL` (по умолчанию
  `http://localhost:30090/api/v1/write`) доступен с хоста. Для kind порт
  `30090` должен быть в `extraPortMappings` (`k8s/kind-config.yaml`);
  для Docker Desktop Kubernetes при недоступности NodePort используйте
  `kubectl -n inet port-forward svc/prometheus 30090:9090`.
