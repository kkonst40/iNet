# Frontend iNet

Веб-клиент iNet на React + TypeScript (Vite). Повторяет прежний интерфейс и маршруты `.html`, но собирается как SPA и раздаётся nginx из Docker-образа.

## Страницы

| URL | Компонент | Назначение |
| --- | --- | --- |
| `/`, `/login.html`, `/index.html` | `features/auth/LoginPage.tsx` | вход |
| `/register.html` | `features/auth/RegisterPage.tsx` | регистрация |
| `/chat.html` | `features/chat/ChatPage.tsx` | чаты, WebSocket, вложения, пересылка, группы |
| `/feed.html` | `features/feed/FeedPage.tsx` | лента, публикация постов, лайки, комментарии |
| `/user.html?id=...` или `?login=...` | `features/feed/UserPage.tsx` | публичный профиль и посты пользователя |
| `/profile.html` | `features/profile/ProfileSettingsPage.tsx` | настройки профиля, аватар с кадрированием, логин и пароль |
| `/followers.html`, `/following.html` | `features/feed/ConnectionsPage.tsx` | подписчики и подписки |

## Разработка

Нужен Node.js 24+ (или используйте `make frontend-check` в Docker):

```bash
cd frontend
npm ci
npm run dev         # http://localhost:5173, /api, /ws и /media проксируются на http://localhost
npm run typecheck
npm run lint
npm run build       # dist/
```

Vite dev-сервер ожидает запущенный стек iNet на `http://localhost` (nginx на 80 порту).

## Сборка и запуск в Docker

`docker compose` собирает `frontend/Dockerfile`: stage `node:24-alpine` выполняет `npm ci && npm run build`, затем `nginx:1.31.11-alpine` получает `dist/` и `nginx.conf`.

```bash
make up              # собирает образ nginx со статикой фронтенда и поднимает стек
make reload-nginx    # проверяет и перечитывает frontend/nginx.conf
make frontend-check  # npm ci + lint + typecheck + build в контейнере
```

Локально `nginx.conf` примонтирован в контейнер, поэтому его правки применяются через `make reload-nginx`. Изменения исходников фронтенда требуют пересборки образа (`make up` или `make load-stack-up`).

## Структура

- `src/features/` — страницы и компоненты по доменам (`auth`, `feed`, `chat`, `profile`).
- `src/components/` — общие `SiteNav`, `Avatar`, `UserSearch`, `PhotoLightbox`, `RelativeTime`.
- `src/lib/` — `auth.ts` (access-токен в памяти, single-flight refresh, 401-retry, WS-тикет), `api.ts`, `chatApi.ts`, `avatarStore.ts`, `errors.ts`, `format.ts`, `toast.tsx`, `time.tsx`, `pageChrome.ts`, `types.ts`.
- `src/styles/` — CSS прежних страниц (`feed.css`, `chat.css`, `profile.css`, `nav.css`, `user.css`, `connections.css`, `auth.css`). `usePageStyles` подключает только стили текущего маршрута, сохраняя изоляцию `body`-правил старой MPA.
- `nginx.conf` — SPA-fallback (`try_files ... /index.html`) и проксирование `/api/*`, `/ws`, `/media/`; внутренние ручки закрыты.

## Особенности клиента

- Access-токен хранится только в памяти вкладки, refresh — в HttpOnly cookie на `/api/sso/`; параллельные 401 объединяются в один refresh, повторный 401 уводит на `/login.html`.
- WebSocket подключается по одноразовому тикету (`POST /api/chat/ws-ticket`) и переподключается через 3 с; события обрабатываются в `ChatPage`.
- Изображения чата и вложения загружаются через авторизованный API (`/api/chat/media/...`) с blob-кешем и лайтбоксом; загрузка файлов — в `svc-media` (`/api/media/uploads?purpose=post|chat`).
- Все навигационные переходы внутри SPA пересоздают страницу (как перезагрузка в старой MPA), поэтому состояние и загрузка данных соответствуют прежнему поведению.
