# Rate limiting в iNet — дизайн и реализация

Статус: **реализовано частично**: per-user/IP-лимитеры в пяти сервисах на
Redis token bucket, точечные `auth_*`/анонимные IP-лимиты, заголовки 429,
метрики и логи сделаны. Edge-лимиты в nginx и fallback-хранилище при отказе
Redis отложены (см. «План миграции»). Раздел «Как было до миграции» сохранён
для контекста; актуальное поведение — в «Текущая реализация».

## Цели и не-цели

Цели:

- Защитить сервисы от анонимного флуда, брутфорса и злоупотреблений
  аутентифицированных пользователей.
- Лимитировать по пользователю (JWT), а не только по IP: пользователи за
  NAT/офисом/CGNAT не должны делить одну квоту, а смена IP не должна обходить
  лимит.
- Сделать разные лимиты для разных классов действий: чтение, запись, создание
  контента, тяжёлые загрузки — вместо одного `IP_RATE_LIMIT` на весь сервис.
- Корректно работать при нескольких репликах сервиса (общие счётчики в Redis
  там, где это нужно).
- Отдавать клиенту понятный 429 (`Retry-After`, `RateLimit-*`), писать
  наблюдаемые метрики и access-log без утечки чувствительных данных.

Не-цели:

- Глобальные квоты на аккаунт/тариф, биллинг, приоритеты трафика.
- Лимитирование gRPC-вызовов между сервисами и Kafka-консьюмеров на этом
  этапе (внутренние ручки `/internal/*` публичным лимитером не покрываются).
- Замена WAF/anti-DDoS на периметре.

## Как было до миграции

| Сервис | Лимитер | Значения | Ключ и место | Redis |
| --- | --- | --- | --- | --- |
| `svc-sso` | отсутствует | — | `/login`, `/register`, `/refresh` не ограничены | есть (`sso-redis`, сессии) |
| `svc-feed` | `IPRateLimiter` in-memory (`golang.org/x/time/rate`) | `IP_RATE_LIMIT=5` rps, `IP_RATE_MAX_BURST=15` | IP, `LimitRate` до `Auth` | есть (`feed-redis`, кеш профилей) |
| `svc-chat` | `IPRateLimiter` + `ConnTracker` in-memory | 5 rps / burst 15; `WSCONNS_PER_IP=10` | IP; `LimitRate` до `Auth`/`TicketAuth`, `ConnTracker` в `/connect` | есть (`chat-redis`, кеш, ws-тикеты, Pub/Sub) |
| `svc-profile` | `IPRateLimiter` in-memory | 5 rps / burst 15 | IP, до `Auth` | нет |
| `svc-media` | `IPRateLimiter` in-memory | 10 rps / burst 30 (дефолт) | IP, до `Auth`; `/internal/*` без лимита | нет |

Проблемы прежней схемы:

- **Один лимит на весь сервис.** `GET /feed` и загрузка фото/медиа имеют
  одинаковую квоту; лимит не отражает стоимость операции и продуктовые
  ограничения (антиспам).
- **Только IP.** Все пользователи за одним NAT делят квоту; один пользователь
  обходит лимит сменой IP. Для `svc-chat` `WSCONNS_PER_IP=10` одновременно
  ломает офис за NAT и не мешает одному пользователю открыть 10 вкладок.
- **In-memory на реплику.** При `N` репликах квота умножается на `N`;
  `ConnTracker` считает соединения отдельно на каждой реплике.
- **`svc-sso` без лимитов.** `/login`, `/register`, `/refresh` не защищены от
  перебора и создания аккаунтов.
- **Нет стандартного контракта 429.** Нет `Retry-After` и `RateLimit-*`;
  клиент не знает, когда повторить запрос.
- **Наблюдаемость.** В warn-логе о 429 в `client_ip` попадает
  `GetRemoteIP` (адрес nginx в Docker-сети), а не реальный IP клиента;
  отдельной метрики отказов нет.
- **Доверие к IP.** `GetRealIP` читает `X-Real-IP`/первый `X-Forwarded-For`.
  Через nginx `X-Real-IP` перезаписывается (`$remote_addr`), но при прямом
  доступе к сервису (dev-порты на `127.0.0.1`, соседний контейнер) заголовок
  можно подделать.

## Текущая реализация

- Во всех пяти сервисах в `internal/api/limit/ratelimiter` лежит одинаковый
  Redis-лимитер: атомарный Lua token bucket (`HMGET`/`HSET`/`PEXPIRE`,
  ключ `ratelimit:<service>:<scope>:<class>:<subject>`), состояния общие для
  всех реплик сервиса. Redis-клиенты: существующие `sso-redis`,
  `feed-redis`, `chat-redis`; для `svc-profile` и `svc-media` добавлены
  собственные `profile-redis` и `media-redis` (в compose и dev-compose).
- Middleware `LimitUser` стоит после `Auth`/`TicketAuth` и ключует по `user_id`
  из JWT/WS-тикета; `LimitIP` ключует по `GetRealIP` (анонимный
  `GET /profiles/{id}/avatar` — класс `public_read`); в `svc-sso`
  дополнительно `LimitLoginKey` — по паре `(IP, SHA-256 логина)` с чтением и
  восстановлением тела запроса.
- Классы маршрутов: `read` (20 rps / burst 40), `write` (2/10),
  `content` (1/5: посты, комментарии, сообщения), `heavy` (1/12: пачка фото
  поста/вложений чата, фото профиля, `ws-ticket`), `public_read` (100/200 на
  IP: анонимный редирект на аватар); в `svc-sso` — `auth_login_ip` (60/мин,
  burst 20), `auth_login_key` (5/мин, burst 3), `auth_register_ip` (20/мин,
  burst 5), `auth_refresh_ip` (120/мин, burst 30). Внутренние ручки
  `/internal/media/*` не лимитируются.
- `svc-chat` ведёт `ConnTracker` на пользователя (`WSCONNS_PER_USER=10`);
  счётчик пока in-memory на реплику, глобальный Redis-реестр соединений с
  lease/TTL — следующий шаг при масштабировании.
- На 429 отдаются `Retry-After` и `RateLimit-Limit/Remaining/Reset` (также на
  успешных ответах), в access-log пишутся `rate_limit_scope`,
  `rate_limit_class`, `client_ip` (реальный IP), `limit`; метрики —
  `rate_limit_rejected_total{scope,class}` и
  `rate_limit_store_errors_total{store,operation}`.
- При ошибке/таймауте Redis (100 мс на проверку) запрос пропускается
  (fail-open), пишется warn `rate_limit_store_error` и метрика; отдельного
  fallback-хранилища пока нет. Edge-лимиты в nginx ещё не добавлены.

## Целевая модель

Два независимых уровня:

1. **Edge (nginx)** — грубая защита по IP от флуда, брутфорса и перебора
   анонимных ручек. Не заменяет бизнес-лимиты.
2. **Сервис** — лимиты по пользователю (из JWT/WS-тикета) и по IP для
   анонимных ручек, раздельно по классам маршрутов.

### Уровень 1: nginx

`frontend/nginx.conf` получает `limit_req_zone`/`limit_conn_zone` по
`$binary_remote_addr` (если перед nginx появится внешний балансировщик —
настроить `real_ip` только на доверенный адрес). 429 от nginx отдаётся в
формате API (`error_kind: rate_limited`) с `Retry-After`.

Стартовые значения (защита от флуда, не рабочие квоты пользователя):

| Зона | Где | Лимит | Комментарий |
| --- | --- | --- | --- |
| `edge_api` | `/api/` | 100 rps, burst 200 на IP | заведомо выше нормального трафика; только против флуда с одного IP |
| `edge_auth` | `/api/sso/login`, `/register`, `/refresh` | 10 rps, burst 20 на IP | грубый слой; семантические лимиты — в `svc-sso` |
| `edge_ws_conn` | `/ws/` | 200 одновременных соединений на IP | анти-абьюз для ботнета; пользовательская квота — в `svc-chat` |

Для нагрузочных прогонов nginx-лимиты нужно поднимать через
`k8s/overlays/loadtest`: текущий `nginx.conf` статический, поэтому в рамках
реализации переводим его в шаблон с `envsubst` (переменные лимитов с
дефолтами) либо монтируем отдельный ConfigMap с конфигом nginx для
load-оверлея. Значения edge-лимитов в load-прогоне — `1000`/`2000` rps и
`500` соединений (добавить их в `k8s/overlays/loadtest` вместе с
nginx-лимитами).

### Уровень 2: middleware в сервисах

Порядок middleware для HTTP-стека:

```text
Logger -> Recovery -> Metrics -> Timeout -> Auth -> RateLimit -> handler
```

`Auth` ставится **до** `RateLimit`: JWT проверяется локально (HS256), поэтому
ключ `user:<id>` доступен без сетевых вызовов, а `Timeout` покрывает и
аутентификацию, и лимитер. Для публичных ручек без `Auth` (например
`GET /profiles/{id}/avatar`) ключ — `ip:<real_ip>`.

Для WebSocket (`GET /connect`): `Logger -> Recovery -> Metrics -> TicketAuth
-> RateLimit -> connector`; невалидные/просроченные тикеты отсекаются
edge-лимитом, после `TicketAuth` доступен `user:<id>` для лимита соединений.
`ConnTracker` переводится с IP на пользователя (`WSCONNS_PER_USER`), per-IP
остаётся на уровне nginx.

Ключи (scopes):

| Scope | Ключ | Когда |
| --- | --- | --- |
| `user` | `id` из JWT или WS-тикета | все аутентифицированные ручки |
| `ip` | реальный IP клиента (доверенный `X-Real-IP` от nginx) | анонимные ручки, `svc-sso` login/register/refresh |
| `auth_login` | `(ip, login)` | `POST /login`: защита конкретной пары от перебора; глобальный per-login счётчик без IP не вводим, чтобы нельзя было заблокировать чужой аккаунт |

Классы и стартовые значения (уточняются по результатам k6-прогонов и
продуктовых требований; все выносятся в env):

| Класс | Назначение | Rate | Burst |
| --- | --- | --- | --- |
| `read` | GET-чтение списков/сущностей/профилей | 20 rps | 40 |
| `write` | обычные изменения: лайк, подписка, переименование/удаление чата, удаление сущности, `PUT /me`, смена пароля/логина | 2 rps | 10 |
| `content` | создание пользовательского контента: пост, комментарий, сообщение, пересылка | 1 rps | 5 |
| `heavy` | загрузка/удаление медиа и фото профиля, `POST /ws-ticket` (burst покрывает пачку до 10 фото поста/5 вложений чата) | 1 rps | 12 |
| `public_read` | анонимный `GET /profiles/{id}/avatar` по IP | 100 rps | 200 |
| `ws-conn` | одновременно активные WS-соединения пользователя (не rate) | 10 шт. | — |
| `auth_login_ip` | `POST /login` по IP | 60/мин | 20 |
| `auth_login_key` | `POST /login` по паре `(ip, login)` | 5/мин | 3 |
| `auth_register_ip` | `POST /register` по IP | 20/мин | 5 |
| `auth_refresh_ip` | `POST /refresh` по IP | 120/мин | 30 |

Для ключа `auth_login` в Redis/логах используется SHA-256 от нормализованного
логина (сырой логин в ключи и атрибуты логов не пишем — см.
[`logging.md`](logging.md)).

### Распределение по сервисам

| Сервис | Маршруты и классы | Scope | Хранилище |
| --- | --- | --- | --- |
| `svc-sso` | `/login`, `/register`, `/refresh` — `auth_*`; `GET /me` — `read`; `POST /logout`, `PUT /updatelogin`, `PUT /updatepassword`, `DELETE /{id}` — `write` | `ip`/`auth_login`/`user` | Redis `sso-redis` (новый код лимитера) |
| `svc-feed` | `GET /feed`, `GET /posts/{id}`, `GET /users/{id}/posts`, `GET /posts/{id}/comments`, `GET /users/...` — `read`; лайки, подписки, удаления — `write`; создание поста/комментария — `content` | `user` | Redis `feed-redis` |
| `svc-chat` | списки/чаты/пользователи/история/медиа — `read`; изменения чатов, удаление/редактирование сообщений — `write`; отправка/пересылка сообщения — `content`; `POST /ws-ticket` — `heavy`; `GET /connect` — `ws-conn` по пользователю | `user` | Redis `chat-redis` для HTTP; счётчик WS-соединений — in-memory для одной реплики, при нескольких репликах Redis-реестр с lease/TTL |
| `svc-profile` | `GET /me`, `/avatars`, `/profiles/*` — `read`; `PUT /me` — `write`; `POST/DELETE /me/photo` — `heavy`; публичный `GET /profiles/{id}/avatar` — `public_read` по IP | `user`/`ip` | Redis `profile-redis` |
| `svc-media` | `POST /uploads` — `heavy`; `DELETE /uploads/{id}` — `write`; `/internal/media/*` — без лимита | `user` | Redis `media-redis` |

## Хранилище и алгоритм

В каждом сервисе — свой пакет лимитера (общего Go-модуля между сервисами
нет, как и для остальных middleware); интерфейс хранилища:

```go
type Decision struct {
    Allowed    bool
    Limit      int
    Remaining  int
    RetryAfter time.Duration
    Reset      time.Duration
}

type Store interface {
    Allow(ctx context.Context, key string, rule Rule) (Decision, error)
}
```

Алгоритм — token bucket: `rate` — скорость пополнения, `burst` — размер
корзины. В текущей реализации используется только Redis-хранилище:
атомарный Lua-скрипт (`EVALSHA`/`EVAL`), ключ
`ratelimit:<service>:<scope>:<class>:<id>`, TTL ключа пересчитывается на каждом
запросе (время полного восстановления корзины + 1 с), клиентский таймаут
проверки — 100 мс. Ключи волатильные: потеря/eviction/рестарт Redis
допустимы. Memory-store в коде не реализован (он не нужен как production-
хранилище; fallback на случай отказа Redis отложен).

### Почему свой Redis на сервис, а не один общий

Едиными должны быть **реализация, контракт и формат ключей**, а не
Redis-инстанс:

- **Границы сервисов.** `svc-sso`, `svc-chat`, `svc-feed`, `svc-profile`,
  `svc-media` — независимые Go-модули и независимые деплои; у первых трёх уже
  есть собственный Redis. Общий Redis связывает их по failure domain,
  конфигурации и ёмкости: всплеск или баг одного сервиса тормозит лимитеры
  всех, а `profile`/`media` получают зависимость от чужого инстанса.
- **Изоляция от других данных.** Для `sso` Redis хранит сессии: давление
  rate-limit-ключей (особенно при переборе IP) не должно конкурировать за
  память с сессиями. Для `sso`/`feed`/`chat` допустимо переиспользовать
  существующий инстанс с отдельным префиксом ключей и TTL, но если он
  становится горячим или общим по памяти — лучше отдельный экземпляр под
  лимиты.
- **Не нужны кросс-сервисные квоты.** Лимиты по классам независимы внутри
  сервиса; атомарности Lua в пределах одного инстанса достаточно. Общий
  счётчик «на все сервисы сразу» усложнил бы владение ключами и диагностику
  без практической пользы.
- **Гибкость деплоя.** `sso`/`feed`/`chat` используют существующие Redis;
  `profile`/`media` получили собственные небольшие инстансы (`profile-redis`,
  `media-redis`) и не зависят от чужих данных. При общем Redis все пять
  сервисов обязаны делить его ёмкость/HA.
- **Что объединяем.** Алгоритм (token bucket/GCRA и Lua-скрипт), имена
  классов и env-переменных, HTTP-контракт (`429`, `Retry-After`,
  `RateLimit-*`), метрики/логи, префикс ключей
  `ratelimit:<service>:<scope>:<class>:<id>`. Код лимитера при этом остаётся
  в каждом сервисе (одинаковый пакет, как остальные middleware) без импортов
  между `svc-*`.

Один общий Redis может быть оправдан только как **отдельный выделенный**
инстанс (не тот, где сессии/кеши) при сознательном приоритете простоты
эксплуатации над изоляцией отказов; для текущей архитектуры рекомендуемый
вариант — Redis на сервис.

Политика деградации при недоступности/таймауте Redis:

Сейчас реализован единый вариант для всех лимитов (fallback-хранилище
отложено): при ошибке/таймауте Redis запрос пропускается (fail-open),
инкрементится `rate_limit_store_errors_total{store="redis",operation="allow"}`
и пишется warn `rate_limit_store_error` с `scope`, `class`, `error`.
Целевая (не реализованная) политика различала бизнес-лимиты (fail-open) и
`auth_*` (локальный fallback, чтобы не открывать брутфорс `/login` при
падении Redis).

## HTTP-контракт, логи и метрики

- Отказ — `429 Too Many Requests`. На 429 отдаётся `Retry-After: <сек>`
  (целое ≥ 1) и заголовки `RateLimit-Limit` (burst), `RateLimit-Remaining: 0`,
  `RateLimit-Reset` (секунды до полного восстановления корзины); те же
  `RateLimit-*` отдаются на успешных ответах.
- Тело ответа — существующий формат сервиса: JSON-конверт `WriteError` с
  `error_kind: rate_limited` (в `svc-sso` исторически текстовые ошибки —
  оставляем его формат либо унифицируем отдельно).
- Access-log: для 429 — уровень `warn`, поля `rate_limit_scope`,
  `rate_limit_class`, `limit`, `client_ip` = реальный IP клиента (исправить
  текущее использование `GetRemoteIP`), `user_id` при наличии. Не логировать
  пароли, токены, тела запросов и сырой логин.
- Метрики: `rate_limit_rejected_total{scope, class}` (малые фиксированные
  наборы значений, без IP/user_id), `rate_limit_store_errors_total{store,
  operation}`. В Grafana добавить панель/алерт по всплеску 429; описать в
  [`metrics.md`](metrics.md).

## Конфигурация

Вместо `IP_RATE_LIMIT`, `IP_RATE_MAX_BURST`, `IP_RATE_CLEANUP_INTERVAL`,
`IP_RATE_IDLE_LIFETIME` и `WSCONNS_PER_IP` — переменные по классам и
хранилищу. Пример для `svc-feed`:

```dotenv
RATE_LIMIT_REDIS_KEY_PREFIX=ratelimit:svc-feed:
RATE_LIMIT_READ_RPS=20
RATE_LIMIT_READ_BURST=40
RATE_LIMIT_WRITE_RPS=2
RATE_LIMIT_WRITE_BURST=10
RATE_LIMIT_CONTENT_RPS=1
RATE_LIMIT_CONTENT_BURST=5
```

Все значения необязательны и имеют дефолты из таблицы классов. Для
`svc-chat` добавляется `RATE_LIMIT_HEAVY_RPS/BURST` (1/12) и
`WSCONNS_PER_USER`; для `svc-profile` — `RATE_LIMIT_HEAVY_*` (1/12),
`RATE_LIMIT_PUBLIC_READ_*` (100/200), `REDIS_*` (по умолчанию
`profile-redis:6379`); для `svc-media` — `RATE_LIMIT_HEAVY_*` (1/12),
`REDIS_*` (по умолчанию `media-redis:6379`). Для `svc-sso` дополнительно
`RATE_LIMIT_AUTH_LOGIN_IP_PER_MINUTE`, `RATE_LIMIT_AUTH_LOGIN_KEY_PER_MINUTE`,
`RATE_LIMIT_AUTH_REGISTER_IP_PER_MINUTE`,
`RATE_LIMIT_AUTH_REFRESH_IP_PER_MINUTE` и их `*_BURST`.

`k8s/overlays/loadtest` — локальный K8s-overlay, который поднимает только
IP-зависимые auth-лимиты `svc-sso` (`auth_login_ip`, `auth_register_ip`,
`auth_refresh_ip`): в k6-прогонах каждый VU работает под своим уникальным
пользователем из seed-пула, а per-user лимиты остаются штатными и проверяются
как в проде; IP-лимиты нужны только потому, что все локальные запросы идут с
одного IP. Штатные ConfigMap/секреты K8s и `.env` не меняются;
`make k8s-load-restore` возвращает базовый слой приложений. Старые переменные
удаляются из `.env.example` сервисов и compose одновременно с переключением
кода; документация сервисов (`README.md`, `AGENTS.md`) обновляется в том же
изменении.

## План миграции

1. [x] **Этот дизайн-документ** — ссылки из `AGENTS.md` и `README.md`.
2. [ ] **nginx edge**: `limit_req`/`limit_conn` по IP, шаблон конфига для
   loadtest-override, 429 с `Retry-After` (отложено, следующий шаг).
3. [x] **`svc-sso` rate limiting**: Redis token bucket, лимиты `auth_*` по IP
   и `(IP, login)` (логин хешируется SHA-256), `user`-лимиты на остальные
   ручки, тесты middleware.
4. [x] **`svc-feed`, `svc-chat`, `svc-profile`, `svc-media`**: классовые
   per-user лимиты после `Auth`, Redis-store во всех четырёх (для profile и
   media добавлены собственные Redis-инстансы), `Retry-After`, `RateLimit-*`,
   метрики, исправлено логирование IP; старые `IP_RATE_*` удалены из
   конфигов/примеров.
5. [~] **`svc-chat` WebSocket**: `WSCONNS_PER_USER` вместо `WSCONNS_PER_IP`
   сделано (in-memory на реплику); глобальный Redis-реестр соединений с
   lease/TTL на соединение — при переходе к нескольким репликам.
6. [x] **Нагрузочная проверка и документация**: обновлены
   `k8s/overlays/loadtest`, `load/README.md`, README/AGENTS сервисов,
   `docs/metrics.md`, `docs/logging.md`, `.env.example` (k6 smoke/average
   проверены с K8s loadtest-overlay).

## Открытые вопросы

- Точные продуктовые значения классов (`read`/`write`/`content`/`heavy`,
  `auth_*`) — стартовые цифры выше нужно подтвердить k6-прогонами и
  требованиями антиспама.
- Edge-лимиты nginx и fallback при отказе Redis (сейчас fail-open для всех
  лимитов, включая `auth_*`).
- Нужна ли дополнительная защита `POST /login` по одному логину (без IP),
  например с задержкой/капчей, без жёсткой блокировки аккаунта.
