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

export const BASE_URL = env('BASE_URL', 'http://localhost').replace(/\/+$/, '');

export function wsBaseUrl() {
    return BASE_URL.replace(/^http/, 'ws');
}
