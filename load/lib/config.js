// Общие настройки нагрузочных сценариев. Все параметры можно переопределить
// через -e ИМЯ=значение или переменные окружения (k6 читает __ENV).

export function env(name, fallback) {
    const value = __ENV[name];
    if (value === undefined || value === '') {
        return fallback;
    }
    return value;
}

export function envInt(name, fallback) {
    const value = env(name, '');
    if (value === '') {
        return fallback;
    }
    const parsed = parseInt(value, 10);
    return isNaN(parsed) ? fallback : parsed;
}

export function envFloat(name, fallback) {
    const value = env(name, '');
    if (value === '') {
        return fallback;
    }
    const parsed = parseFloat(value);
    return isNaN(parsed) ? fallback : parsed;
}

const rawBaseUrl = env('BASE_URL', 'http://localhost:30080').trim();
const normalizedBaseUrl = rawBaseUrl.replace(/\/+$/, '');

// Сценарии обращаются к корню стенда (/api/..., /ws/..., /media/...), поэтому
// путь и параметры в BASE_URL не поддерживаются.
if (!/^https?:\/\/[^/?#]+$/i.test(normalizedBaseUrl)) {
    throw new Error(
        'BASE_URL должен быть корнем стенда вида http://host:port или https://host ' +
        '(без пути, параметров и якоря), получено: ' + rawBaseUrl
    );
}

export const BASE_URL = normalizedBaseUrl;

export function wsBaseUrl() {
    return BASE_URL.replace(/^http/, 'ws');
}
