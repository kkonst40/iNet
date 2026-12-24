# AGENTS.md — iNet

Корневые правила и карта монорепозитория для ИИ-агентов. Перед работой с сервисом прочитай его `svc-<name>/AGENTS.md`: там команды, структура и инварианты.

## Проект

iNet — социальная сеть: пять независимых Go-сервисов, веб-клиент и инфраструктура. Docker Compose используется для локальной разработки и нагрузочных прогонов; Kubernetes — для локального кластера (`k8s/`) и прод/препрода.

| Каталог | Ответственность | Документация |
| --- | --- | --- |
| `svc-sso/` | Аккаунты, логин/пароль, JWT-сессии, gRPC `UserService`, события `user-events` | [AGENTS.md](svc-sso/AGENTS.md), [README.md](svc-sso/README.md) |
| `svc-profile/` | Публичные профили, аватары, gRPC `ProfileService`, события `profile-events` | [AGENTS.md](svc-profile/AGENTS.md), [README.md](svc-profile/README.md) |
| `svc-feed/` | Подписки, лента, посты, лайки, комментарии | [AGENTS.md](svc-feed/AGENTS.md), [README.md](svc-feed/README.md) |
| `svc-chat/` | Личные и групповые чаты, сообщения, вложения, WebSocket | [AGENTS.md](svc-chat/AGENTS.md), [README.md](svc-chat/README.md) |
| `svc-media/` | Загрузка и обработка фото постов и вложений чата (S3/MinIO) | [AGENTS.md](svc-media/AGENTS.md), [README.md](svc-media/README.md) |
| `frontend/` | React + TypeScript SPA (Vite), стили страниц и `nginx.conf` (проксирование `/api/*`, `/ws`, `/media/`) | [AGENTS.md](frontend/AGENTS.md), [README.md](frontend/README.md) |
| `scripts/` | Вспомогательные проверки репозитория (`check-agents.sh`: ссылки и лимиты `AGENTS.md`) | — |
| `k8s/` | Kustomize-манифесты локального Kubernetes: инфраструктура, 5 сервисов, nginx, Job-ы миграций/топиков, опциональная наблюдаемость | [AGENTS.md](k8s/AGENTS.md), [README.md](k8s/README.md) |
| `load/` | Нагрузочные k6-сценарии: seed-пул, средняя (`average.js`) и максимальная (`stress.js`) нагрузка, скрипты запуска `run.sh`/`run.ps1`, отчёты и метрики для Grafana | [README.md](load/README.md) |
| `docs/` | Общие контракты: [logging.md](docs/logging.md), [metrics.md](docs/metrics.md), [rate-limiting.md](docs/rate-limiting.md), [user-events.md](docs/user-events.md), [profile-events.md](docs/profile-events.md) | — |
| `kafka/`, `prometheus/`, `grafana/`, `alertmanager/` | Топики, метрики/алерты, дашборды | — |
| `docker-compose.yaml`, `docker-compose.loadtest.yaml`, `Makefile` | Локальный стек, локальный loadtest-override лимитов и служебные команды | [README.md](README.md) |

## Команды

Из корня репозитория:

```bash
make up                # локальный стек (nginx:80, порты сервисов только на 127.0.0.1)
make down              # остановить локальный стек (volumes сохраняются)
make down-v            # остановить и удалить volumes локального стека
make migrate           # все сервисы; или make migrate-sso / -chat / -feed / -profile / -media
make test-integration  # интеграционные тесты всех сервисов (нужен Docker)
make lint              # golangci-lint во всех сервисах
make check-alerts      # проверка конфигов Prometheus/Alertmanager
make reload-nginx      # после правки frontend/nginx.conf
make frontend-check    # lint + typecheck + build фронтенда в контейнере Node
make k8s-kind-cluster  # локальный kind-кластер inet (NodePort 30080; kindest/node:v1.32.0)
make k8s-kind-up       # собрать/загрузить образы и выкатить стек в kind
make k8s-up            # то же для Docker Desktop Kubernetes (локальные образы)
make k8s-status        # pod-ы, service-ы, PVC и Job-ы в namespace inet
make k8s-logs          # логи pod-ов inet
make k8s-down          # удалить namespace inet и его данные
make load-stack-up     # изолированный load-стек i-load (локальный стек стоп без -v) + миграции
./load/run.sh seed     # пул пользователей/постов/чатов для k6 (нужен после load-stack-up); PowerShell: .\load\run.ps1 seed
./load/run.sh smoke    # быстрая проверка, затем average / stress (те же скрипты run.sh/run.ps1)
make load-stack-down   # удалить load-стек и volumes i-load_* (локальные данные целы)
make load-up           # альтернатива: прогон на текущем локальном стеке (лимиты)
make load-restore      # вернуть штатные лимиты локального стека
```

Перед первым запуском скопируй `.env.example` → `.env` в корне и в каждом сервисе, см. [README.md](README.md). `.env` не коммитить.

Внутри `svc-<name>/`:

```bash
go test ./...
go vet ./...
golangci-lint run
go test -tags=integration -count=1 ./internal/integration/...   # testcontainers, нужен Docker
go run ./cmd/migrate
go run ./cmd/server
```

## Общие правила

- Каждый сервис — отдельный Go-модуль (`github.com/kkonst40/svc-<name>`, Go 1.27.1). Импортов между сервисами нет: общие контракты передаются через gRPC (`proto/*.proto`, сгенерированные копии в `internal/gen/`), Kafka-события (структуры дублируются в каждом сервисе по `docs/*.md`) и HTTP/JWT.
- `internal/gen/**` и `*.pb.go` — сгенерированный код, руками не редактировать. Актуальные контракты — в `svc-*/proto/*.proto`.
- CI (`.github/workflows/ci.yml`) в каждом сервисе проверяет `gofmt`, `go vet ./...`, `go test -race -count=1 -shuffle=on ./...`, `golangci-lint run` (`.golangci.yml`: стандартные линтеры + `errorlint`, `nilerr`, `sqlclosecheck`) и интеграционные тесты с `-tags=integration`. Перед завершением задачи прогони эти проверки в затронутых сервисах.
- JWT: HS256, общие `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE`, claims `id`, `userName`, `sid`, `iss`, `aud`, `exp`; каждый сервис проверяет токен локально.
- Kafka: контракты событий — в [docs/user-events.md](docs/user-events.md) и [docs/profile-events.md](docs/profile-events.md); топики объявлены в `kafka/topics.txt`. Изменение контракта требует синхронного обновления продюсера, всех потребителей и документа. У каждого потребителя своя consumer group; доставка at-least-once, потребители должны быть идемпотентны.
- HTTP-сервисы слушают `8080`, gRPC — `50051` внутри Docker-сети; в локальном `docker-compose.yaml` наружу (на `127.0.0.1`) проброшены порты сервисов и мониторинга, nginx доступен на `80`. Внутренние ручки (например, `/internal/...` в `svc-media`) не должны попадать в публичный nginx. `docker-compose.yaml` и `docker-compose.loadtest.yaml` — только локальные; для prod/preprod используется Kubernetes.
- Наблюдаемость: только `log/slog` и `audit.Success` для успешных бизнес-действий; стандартный `log` и `fmt.Print*` в runtime-коде не использовать. Не логируй пароли, токены, тела запросов/ответов, тексты сообщений и персональные данные. Метрики — отдельный HTTP-сервер `METRICS_PORT` с `/metrics` (см. [docs/logging.md](docs/logging.md), [docs/metrics.md](docs/metrics.md)).
- Нагрузочные сценарии — в `load/` (k6, без Node.js), запуск прогонов — через `load/run.sh` или `load/run.ps1` (параметр `BASE_URL` направляет их на удалённый стенд, см. `load/README.md`); модель нагрузки — «1 VU = 1 уникальный пользователь из seed-пула» (seed по умолчанию создаёт 300 пользователей и покрывает `MAX_VUS=300`), per-user лимиты в прогонах остаются штатными. Локальный override `docker-compose.loadtest.yaml` поднимает только IP-зависимые auth-лимиты `svc-sso` (`auth_login_ip`/`auth_register_ip`/`auth_refresh_ip`), так как все локальные k6-запросы идут с одного IP. Рекомендуемый путь — изолированный проект `i-load` (`make load-stack-up`/`load-stack-down`, свои volumes `i-load_*`, удаляются `down -v` без затрагивания локальных данных); альтернатива — прогон на текущем локальном стеке через `make load-up`/`load-restore`. k6 пишет метрики в Prometheus через remote write (`--web.enable-remote-write-receiver` в compose) и дашборд `inet-loadtest`; три независимых запуска: `smoke`, `average`, `stress`.
- Миграции: только новый нумерованный файл в `svc-*/migrations/` (встроены через `migrations/embed.go`); уже применённые миграции не редактировать.
- Секреты, токены и `.env` в репозиторий не коммитить (включая `k8s/overlays/local/secrets.env`; в git только `secrets.env.example`).

## Актуальность AGENTS.md

`AGENTS.md` — часть изменения, а не задача «потом». Если меняешь команды, структуру, зависимости, контракты, порты, переменные окружения или инварианты — обнови соответствующий `svc-*/AGENTS.md` (и вынесенный файл в `svc-<name>/docs/`, если раздел туда вынесен) в том же изменении/PR. Заметил устаревшую информацию по пути — исправь сразу.

| Что изменилось | Что обновить |
| --- | --- |
| Команда, переменная окружения, порт, compose-сервис | `svc-*/AGENTS.md` (разделы «Команды»/«Границы») и `README.md` сервиса |
| Пакет, слой, проводка, зависимость | раздел «Архитектура» в `svc-*/AGENTS.md` или вынесенный `docs/ARCHITECTURE.md`; при изменении связей между сервисами — таблица в этом файле |
| Kafka-событие, gRPC proto, JWT, межсервисный HTTP-контракт | `svc-*/AGENTS.md`, при необходимости этот файл и `docs/*.md` |
| Новый инвариант, жизненный цикл, архитектурное решение | `svc-*/AGENTS.md` или `svc-<name>/docs/DECISIONS.md` |
| `AGENTS.md` или его раздел превысил лимит (150/40 строк) | сначала перенести детали в `<dir>/docs/<ТЕМА>.md`, затем оставить в `AGENTS.md` резюме 3–7 строк и ссылку; не удалять информацию ради лимита |
| Новый/удалённый `svc-*` или общий каталог | таблица «Проект» в этом файле |

## Если AGENTS.md разрастается

**Главный инвариант: информация не удаляется, а переносится.** Нельзя сокращать или вычёркивать факты, команды, инварианты и ограничения только ради того, чтобы уложиться в лимит.

- Лимиты действуют для **любого** `AGENTS.md` (корень, `svc-*`, `frontend/`, `k8s/` и т.д.): **файл — не больше 150 строк, раздел — не больше 40 строк** (пустые строки-разделители перед следующим заголовком не считаются). Это проверяет `scripts/check-agents.sh` в CI (`make check-agents`). Пока лимиты соблюдаются, информация живёт в `AGENTS.md`.
- Если файл или раздел превышает лимит либо детали нужны только для узкой задачи, действуй по шагам:
  1. Определи тему и файл: `ARCHITECTURE.md` (слои, потоки данных, взаимодействия), `DECISIONS.md` (инварианты и почему так), `OPERATIONS.md` (миграции, фоновые задачи, troubleshooting), при необходимости `TESTING.md`, `EVENTS.md` или другой `<ТЕМА>.md`. Создавай только реально нужные файлы, заранее ничего не заводи.
  2. Создай файл: `svc-<name>/docs/<ТЕМА>.md` — для сервиса, `docs/<ТЕМА>.md` — для общих правил, `<dir>/docs/<ТЕМА>.md` — для `frontend/`, `k8s/` и других корневых каталогов.
  3. Перенеси туда полные детали без потери фактов, команд, путей, контрактов и ограничений. Если сомневаешься, нужна ли деталь, — перенеси, а не удаляй.
  4. В `AGENTS.md` оставь краткое резюме (3–7 строк) и относительную ссылку на вынесенный файл. Детали не дублируй: истина — в вынесенном файле, резюме — навигация.
  5. Обнови строку «Источники истины»/таблицу документации и проверь, что ссылка ведёт на существующий файл. При обновлении деталей правь вынесенный файл и проверяй, что резюме и ссылка соответствуют ему.
- **Сокращать текст в `AGENTS.md` можно только** за счёт переноса полного содержания в вынесенный документ **или** удаления устаревшей/опровергнутой информации (это отдельное осознанное изменение, а не способ уложиться в лимит).

## Перед завершением задачи

- [ ] Затронутые `AGENTS.md` и вынесенные `docs/*.md` актуальны.
- [ ] Если `AGENTS.md` или его раздел превысил лимит (150/40 строк), детали перенесены в `docs/<ТЕМА>.md`, а в `AGENTS.md` остались резюме и ссылка; уникальная информация не удалена ради сокращения.
- [ ] Новые относительные ссылки в `AGENTS.md` ведут на существующие файлы (это проверяет CI-job `agents`).
- [ ] Прогнаны проверки в затронутых сервисах (`gofmt`, `go vet ./...`, `go test -race -count=1 -shuffle=on ./...`, при необходимости `golangci-lint run` и интеграционные тесты).
