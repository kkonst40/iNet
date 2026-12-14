# Контракт событий `profile-events`

`svc-profile` публикует события об изменениях публичного профиля. Топик
читают сервисы, которым нужны актуальные `login` и `nickname` пользователя:
`svc-chat` и `svc-feed`.

## Топик и ключ

Топик `profile-events` объявлен в `kafka/topics.txt`. Kafka-key:
`user_<user_id>`. События одного пользователя попадают в одну партицию.

Consumer group у каждого сервиса своя: `svc-chat` использует
`chat-profile-consumer-group`, `svc-feed` — `feed-profile-consumer-group`.

## Конверт

```json
{
  "id": "0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10",
  "type": "PROFILE_UPDATED",
  "schema_version": 1,
  "occurred_at": "2026-12-12T14:00:00Z",
  "payload": {
    "user_id": "0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10",
    "login": "alice",
    "nickname": "Alice",
    "avatar_url": "/media/users/0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10/photo_avatar.jpg",
    "revision": 42
  }
}
```

`avatar_url` — публичный URL уменьшенного квадратного аватара (тот же, что
отдаёт HTTP API `svc-profile`). Пустая строка означает, что у пользователя
нет фото.

`revision` — монотонно растущая версия профиля. Она увеличивается в той же
транзакции, что и изменение `profiles`, и позволяет потребителю игнорировать
повторные и устаревшие события.

## События

### `PROFILE_UPDATED`

Публикуется:

- после изменения `profiles.login` (включая применение `LOGIN_UPDATE`);
- после изменения `profiles.nickname`;
- после загрузки или удаления фото профиля (вместе с `revision`).

При изменении только `bio` или `birth_date` событие не публикуется.

## Доставка

- Публикация идёт через outbox `svc-profile`: изменение профиля и запись
  события в `profile_outbox` выполняются в одной транзакции.
- Kafka даёт at-least-once; outbox может опубликовать событие повторно.
- Потребители обязаны быть идемпотентными. `svc-chat` и `svc-feed` применяют
  событие к Redis-кэшу только если `revision` больше сохранённого.
- В Redis кэшируются `login`, `nickname`, `avatar_url` и `revision`
  пользователя.
- Неизвестная `schema_version` или `type`, битый JSON и неверный payload —
  poison message: ошибка логируется, offset коммитится.
- Временные ошибки (Redis/БД) не коммитятся и перечитываются после рестарта.
