// Аутентификация на фронте:
//   - access-токен живёт только в памяти вкладки (перезагрузка = refresh);
//   - refresh-токен — в HttpOnly cookie с path=/api/sso/, сюда не попадает;
//   - каждый вызов /api/sso/refresh ротирует refresh-токен, поэтому параллельные
//     401 собираются в один запрос (single-flight), а гонка вкладок
//     закрывается grace-окном на стороне sso.
window.auth = (() => {
    let accessToken = null;
    let refreshInFlight = null;

    const LOGIN_URL = '/login.html';

    function redirectToLogin() {
        if (window.location.pathname !== LOGIN_URL) {
            window.location.href = LOGIN_URL;
        }
    }

    async function doRefresh() {
        const response = await fetch('/api/sso/refresh', {
            method: 'POST',
            credentials: 'include',
        });

        if (!response.ok) {
            accessToken = null;

            const error = new Error(`refresh failed: ${response.status}`);
            if (response.status === 401 || response.status === 403) {
                error.authFailed = true;
                redirectToLogin();
            }

            throw error;
        }

        const data = await response.json();
        accessToken = data.accessToken;
        return accessToken;
    }

    // Single-flight refresh: параллельные запросы, словившие 401, ждут один
    // и тот же промис вместо того, чтобы ротировать токен каждый сам за себя.
    function refreshOnce() {
        if (!refreshInFlight) {
            refreshInFlight = doRefresh().finally(() => {
                refreshInFlight = null;
            });
        }
        return refreshInFlight;
    }

    async function ensureToken() {
        return accessToken !== null ? accessToken : refreshOnce();
    }

    // fetch с авторизацией. На 401 — один refresh и один повтор; если и он
    // не помог, сессия мертва и пользователь уходит на логин.
    async function apiFetch(url, options = {}) {
        const doFetch = async (token) => {
            const headers = new Headers(options.headers || {});
            headers.set('Authorization', `Bearer ${token}`);
            return fetch(url, { ...options, headers, credentials: 'include' });
        };

        let response = await doFetch(await ensureToken());

        if (response.status === 401) {
            accessToken = null;
            let newToken;
            try {
                newToken = await refreshOnce();
            } catch (err) {
                redirectToLogin();
                throw err;
            }
            response = await doFetch(newToken);
            if (response.status === 401) {
                redirectToLogin();
            }
        }

        return response;
    }

    async function login(login, password, deviceId) {
        const response = await fetch('/api/sso/login', {
            method: 'POST',
            credentials: 'include',
            headers: {
                'Content-Type': 'application/json',
                'X-Device-Id': deviceId,
            },
            body: JSON.stringify({ login, password }),
        });

        if (response.ok) {
            const data = await response.json();
            accessToken = data.accessToken;
        }

        return response;
    }

    async function logout(deviceId) {
        try {
            const headers = {};
            if (deviceId) {
                headers['X-Device-Id'] = deviceId;
            }
            return await apiFetch('/api/sso/logout', { method: 'POST', headers });
        } finally {
            accessToken = null;
        }
    }

    // Браузер не может прикрепить Authorization к WS-рукопожатию, поэтому
    // обмениваем access-токен на одноразовый тикет и коннектимся с ним.
    async function openWebSocket(path) {
        // Используем apiFetch, чтобы при истёкшем access-токене сработал
        // штатный refresh и повтор запроса.
        const response = await apiFetch('/api/chat/ws-ticket', {
            method: 'POST',
        });

        if (response.status === 401) {
            // Сессия мертва: даже свежий access-токен не помог.
            redirectToLogin();
            const error = new Error('ws ticket rejected');
            error.authFailed = true;
            throw error;
        }
        if (!response.ok) {
            throw new Error(`ws ticket failed: ${response.status}`);
        }

        const data = await response.json();
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        const url = `${protocol}//${window.location.host}${path}?ticket=${encodeURIComponent(data.ticket)}`;
        return new WebSocket(url);
    }

    // Возвращает payload access-токена. Используется только для отображения;
    // сервер всё равно проверяет подпись.
    function getTokenPayload() {
        if (!accessToken) {
            return null;
        }

        try {
            const payloadPart = accessToken.split('.')[1];
            if (!payloadPart) {
                return null;
            }

            const base64 = payloadPart.replace(/-/g, '+').replace(/_/g, '/');
            const padded = base64 + '='.repeat((4 - base64.length % 4) % 4);

            return JSON.parse(atob(padded));
        } catch (error) {
            return null;
        }
    }

    function getUserID() {
        const payload = getTokenPayload();
        return payload && payload.id ? payload.id : null;
    }

    function getUserName() {
        const payload = getTokenPayload();
        if (!payload) {
            return null;
        }

        return payload.userName || payload.login || null;
    }

    return {
        apiFetch,
        login,
        logout,
        refreshOnce,
        openWebSocket,
        getUserID,
        getUserName,
        get token() { return accessToken; },
    };
})();
