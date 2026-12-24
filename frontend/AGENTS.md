# AGENTS.md — frontend

React + TypeScript SPA (Vite) iNet. Раздаётся nginx из Docker-образа; проксирует `/api/*`, `/ws`, `/media/`.

## Границы ответственности

- Владеет: всеми страницами веб-клиента (вход, регистрация, чаты, лента, профиль, настройки, подписки/подписчики), клиентской авторизацией (access-токен в памяти, refresh в HttpOnly cookie), WebSocket-чатом, загрузкой медиа и `nginx.conf`.
- Не владеет: бизнес-данными и сессиями — источники истины сервисы `svc-*`; контракты HTTP/gRPC/WS описаны в их README и `docs/`.
- Чистые URL: `/login`, `/register`, `/chat`, `/feed`, `/user?id=...`, `/profile`, `/followers`, `/following`; `/` отдаёт страницу входа. Старые адреса `*.html` редиректятся в `App.tsx` на чистые пути с сохранением query/hash. Прямые заходы обслуживает SPA-fallback nginx на `index.html`.

## Команды

Из `frontend/` (нужен Node.js 24+; на хосте не обязателен — см. `make frontend-check`):

```bash
npm ci
npm run dev          # Vite dev-сервер с прокси /api, /ws, /media на http://localhost
npm run typecheck    # tsc -b
npm run lint         # eslint
npm run build        # tsc -b && vite build -> dist/
```

Из корня:

```bash
make up              # собирает образ nginx со статикой React и поднимает стек
make reload-nginx    # после правки frontend/nginx.conf
make frontend-check  # npm ci + lint + typecheck + build в контейнере node:24-alpine
```

## Архитектура

- `src/main.tsx`, `src/App.tsx` — `BrowserRouter`; маршруты по чистым путям (`/login`, `/register`, `/chat`, `/feed`, `/user?id=...`, `/profile`, `/followers`, `/following`), `/` — вход. Старые `*.html`-адреса редиректятся на чистые с сохранением query/hash. `<Routes key={location.key}>` пересоздаёт дерево при каждом переходе, как перезагрузка страницы в старой MPA.
- `src/features/{auth,feed,chat,profile}/` — страницы и компоненты: `FeedPage`, `UserPage`, `ConnectionsPage`, `PostCard`, `CommentsSection`, `ChatPage`, `ProfileSettingsPage`, `CropModal`.
- `src/components/` — общие `SiteNav`, `Avatar` (батчевая загрузка аватаров через `avatarStore`), `UserSearch`, `PhotoLightbox`, `RelativeTime`.
- `src/lib/` — `auth` (single-flight refresh, 401 retry, WS-тикет), `api` (feed/profile), `chatApi`, `errors`, `format`, `avatarStore`, `toast`, `time`, `pageChrome`.
- `src/styles/` — исходные CSS страниц. `usePageStyles` подключает только CSS текущей страницы (импорт `?inline` в один `<style>`), поэтому `body`-правила чата и ленты не конфликтуют; `useBodyClass('with-site-nav')` и `useDocumentTitle` поддерживают разметку и заголовки.
- `nginx.conf` — SPA-fallback, прокси `/api/*`, `/ws`, `/media/`; `/api/media/internal/` и `/internal/` закрыты, `/ws` редиректит на `/ws/`. После правки — `make reload-nginx`.
- `Dockerfile` — multi-stage: `node:24-alpine` собирает `dist/`, `nginx:1.31.11-alpine` раздаёт статику и конфиг.

При изменении API, маршрутов, nginx или команд обновляй этот файл и [README.md](README.md); общие правила — в [корневом AGENTS.md](../AGENTS.md).
