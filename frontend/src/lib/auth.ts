let accessToken: string | null = null;
let refreshInFlight: Promise<string> | null = null;

const LOGIN_URL = '/login.html';

export interface AuthError extends Error {
    authFailed?: boolean;
}

function authError(message: string, authFailed = false): AuthError {
    const error = new Error(message) as AuthError;
    error.authFailed = authFailed;
    return error;
}

export interface JwtPayload {
    id?: string;
    userName?: string;
    login?: string;
    sid?: string;
    iss?: string;
    aud?: string | string[];
    exp?: number;
}

export function redirectToLogin(): void {
    if (window.location.pathname !== LOGIN_URL) {
        window.location.href = LOGIN_URL;
    }
}

async function doRefresh(): Promise<string> {
    const response = await fetch('/api/sso/refresh', {
        method: 'POST',
        credentials: 'include',
    });

    if (!response.ok) {
        accessToken = null;

        const error = authError(`refresh failed: ${response.status}`);
        if (response.status === 401 || response.status === 403) {
            error.authFailed = true;
            redirectToLogin();
        }

        throw error;
    }

    const data = await response.json() as { accessToken: string };
    accessToken = data.accessToken;
    return accessToken;
}

// Single-flight refresh: parallel requests that hit 401 wait for one refresh
// instead of rotating the refresh token once per request.
export function refreshOnce(): Promise<string> {
    if (!refreshInFlight) {
        refreshInFlight = doRefresh().finally(() => {
            refreshInFlight = null;
        });
    }
    return refreshInFlight;
}

async function ensureToken(): Promise<string> {
    return accessToken !== null ? accessToken : refreshOnce();
}

export async function apiFetch(url: string, options: RequestInit = {}): Promise<Response> {
    const doFetch = async (token: string): Promise<Response> => {
        const headers = new Headers(options.headers || {});
        headers.set('Authorization', `Bearer ${token}`);
        return fetch(url, { ...options, headers, credentials: 'include' });
    };

    let response = await doFetch(await ensureToken());

    if (response.status === 401) {
        accessToken = null;
        let newToken: string;
        try {
            newToken = await refreshOnce();
        } catch (error) {
            redirectToLogin();
            throw error;
        }
        response = await doFetch(newToken);
        if (response.status === 401) {
            redirectToLogin();
        }
    }

    return response;
}

export async function login(loginName: string, password: string, deviceId: string): Promise<Response> {
    const response = await fetch('/api/sso/login', {
        method: 'POST',
        credentials: 'include',
        headers: {
            'Content-Type': 'application/json',
            'X-Device-Id': deviceId,
        },
        body: JSON.stringify({ login: loginName, password }),
    });

    if (response.ok) {
        const data = await response.json() as { accessToken: string };
        accessToken = data.accessToken;
    }

    return response;
}

export async function logout(deviceId: string | null): Promise<Response> {
    try {
        const headers: Record<string, string> = {};
        if (deviceId) {
            headers['X-Device-Id'] = deviceId;
        }
        return await apiFetch('/api/sso/logout', { method: 'POST', headers });
    } finally {
        accessToken = null;
    }
}

// A browser cannot attach Authorization to the WebSocket handshake, so the
// access token is exchanged for a one-time ticket first.
export async function openWebSocket(path: string): Promise<WebSocket> {
    const response = await apiFetch('/api/chat/ws-ticket', {
        method: 'POST',
    });

    if (response.status === 401) {
        redirectToLogin();
        throw authError('ws ticket rejected', true);
    }
    if (!response.ok) {
        throw new Error(`ws ticket failed: ${response.status}`);
    }

    const data = await response.json() as { ticket: string };
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${protocol}//${window.location.host}${path}?ticket=${encodeURIComponent(data.ticket)}`;
    return new WebSocket(url);
}

export function getTokenPayload(): JwtPayload | null {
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
        return JSON.parse(atob(padded)) as JwtPayload;
    } catch {
        return null;
    }
}

export function getUserID(): string | null {
    const payload = getTokenPayload();
    return payload && payload.id ? payload.id : null;
}

export function getUserName(): string | null {
    const payload = getTokenPayload();
    if (!payload) {
        return null;
    }
    return payload.userName || payload.login || null;
}

export function getAccessToken(): string | null {
    return accessToken;
}
