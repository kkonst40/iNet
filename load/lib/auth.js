import http from 'k6/http';
import { BASE_URL } from './config.js';
import { decodeJwtPayload, mergeTags, uuidv4 } from './util.js';
import { metrics } from './metrics.js';

const DEFAULT_OK = [200, 201, 204];

function isAllowed(status, allowed) {
    return allowed.indexOf(status) !== -1;
}

// K6 cookie jar принадлежит VU, а не объекту сессии: при нескольких сессиях
// в одном VU (wsPairs, seed) общий jar перезаписывает refresh-cookie чужим
// пользователем. Поэтому храним cookie каждой сессии отдельно, передаём их
// явно в /refresh и сразу очищаем VU jar, чтобы он не подмешивал старые cookie.
function collectCookies(res, jar) {
    const cookies = res.cookies || {};
    const names = Object.keys(cookies);
    for (let i = 0; i < names.length; i++) {
        const list = cookies[names[i]] || [];
        for (let j = 0; j < list.length; j++) {
            const cookie = list[j];
            if (!cookie || typeof cookie.name !== 'string') {
                continue;
            }
            if (typeof cookie.max_age === 'number' && cookie.max_age < 0) {
                delete jar[cookie.name];
            } else if (typeof cookie.value === 'string') {
                jar[cookie.name] = cookie.value;
            }
        }
    }
}

function clearCookies(jar) {
    const names = Object.keys(jar);
    for (let i = 0; i < names.length; i++) {
        delete jar[names[i]];
    }
}

function cookieHeader(jar) {
    const names = Object.keys(jar);
    const parts = [];
    for (let i = 0; i < names.length; i++) {
        parts.push(names[i] + '=' + jar[names[i]]);
    }
    return parts.join('; ');
}

function clearVUCookieJar() {
    try {
        http.cookieJar().clear(BASE_URL);
    } catch (e) {
        // jar недоступен в текущем контексте — сессия всё равно использует
        // только явно сохранённые cookie
    }
}

function doRequest(service, action, method, path, opts, token, allowed) {
    const headers = {};
    let key;
    if (opts.headers) {
        for (key in opts.headers) {
            if (Object.prototype.hasOwnProperty.call(opts.headers, key)) {
                headers[key] = opts.headers[key];
            }
        }
    }
    if (!opts.noAuth) {
        headers.Authorization = 'Bearer ' + token;
    }

    let body = null;
    if (opts.form) {
        // k6 сам выставит multipart/form-data с boundary.
        body = opts.form;
    } else if (opts.body !== undefined && opts.body !== null) {
        headers['Content-Type'] = 'application/json';
        body = JSON.stringify(opts.body);
    }

    const params = {
        headers: headers,
        tags: mergeTags({ service: service, action: action }, opts.tags || {}),
        responseCallback: http.expectedStatuses.apply(null, allowed),
    };

    return http.request(method, BASE_URL + path, body, params);
}

// Сессия одного пользователя: логин по требованию, X-Device-Id, refresh
// access-токена через HttpOnly cookie и повтор запроса после 401.
export function createSession(user, options) {
    options = options || {};
    const deviceId = options.deviceId || uuidv4();
    const extraTags = options.tags || {};
    let token = null;
    const refreshCookies = {};

    const session = {
        user: user,
        deviceId: deviceId,
        accessToken: null,

        login: function () {
            const res = http.post(
                BASE_URL + '/api/sso/login',
                JSON.stringify({ login: user.login, password: user.password }),
                {
                    headers: {
                        'Content-Type': 'application/json',
                        'X-Device-Id': deviceId,
                    },
                    tags: mergeTags({ service: 'sso', action: 'login' }, extraTags),
                    responseCallback: http.expectedStatuses(200),
                }
            );
            clearCookies(refreshCookies);
            collectCookies(res, refreshCookies);
            clearVUCookieJar();
            if (res.status === 200) {
                token = res.json('accessToken');
                session.accessToken = token;
                if (!user.id) {
                    const payload = decodeJwtPayload(token);
                    if (payload && payload.id) {
                        user.id = payload.id;
                    }
                }
            } else {
                metrics.apiErrors.add(1, mergeTags({ service: 'sso', action: 'login' }, extraTags));
            }
            return res;
        },

        refresh: function () {
            const cookie = cookieHeader(refreshCookies);
            if (!cookie) {
                return false;
            }
            const res = http.post(BASE_URL + '/api/sso/refresh', null, {
                headers: { Cookie: cookie },
                tags: mergeTags({ service: 'sso', action: 'refresh' }, extraTags),
                responseCallback: http.expectedStatuses(200),
            });
            collectCookies(res, refreshCookies);
            clearVUCookieJar();
            if (res.status === 200) {
                token = res.json('accessToken');
                session.accessToken = token;
                return true;
            }
            return false;
        },

        ensureToken: function () {
            if (token === null) {
                session.login();
            }
            return token;
        },

        request: function (service, action, method, path, opts) {
            opts = opts || {};
            const allowed = opts.expectedStatuses || DEFAULT_OK;
            if (!opts.noAuth && token === null) {
                session.login();
            }

            let res = doRequest(service, action, method, path, opts, token, allowed);

            if (res.status === 401 && !opts.noAuth) {
                if (!session.refresh()) {
                    session.login();
                }
                res = doRequest(service, action, method, path, opts, token, allowed);
            }

            if (!isAllowed(res.status, allowed)) {
                metrics.apiErrors.add(
                    1,
                    mergeTags({ service: service, action: action }, extraTags)
                );
            }
            return res;
        },
    };

    return session;
}
