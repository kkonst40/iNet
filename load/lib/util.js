import encoding from 'k6/encoding';

// UUID v4 для заголовка X-Device-Id. Криптостойкость не нужна: серверу важно
// лишь, чтобы значение было валидным UUID.
export function uuidv4() {
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function (c) {
        const r = Math.floor(Math.random() * 16);
        const v = c === 'x' ? r : (r & 0x3) | 0x8;
        return v.toString(16);
    });
}

export function header(res, name) {
    const headers = res.headers || {};
    const lower = name.toLowerCase();
    const keys = Object.keys(headers);
    for (let i = 0; i < keys.length; i++) {
        if (keys[i].toLowerCase() === lower) {
            return headers[keys[i]];
        }
    }
    return '';
}

// ID созданного ресурса берём из Location: /posts/{id}, /chats/{id} и т.п.
export function parseLocationId(res) {
    const location = header(res, 'Location');
    if (!location) {
        return null;
    }
    const clean = String(location).split('?')[0].replace(/\/+$/, '');
    const parts = clean.split('/');
    const id = parts[parts.length - 1];
    return id ? id : null;
}

export function decodeJwtPayload(token) {
    try {
        const payloadPart = token.split('.')[1];
        if (!payloadPart) {
            return null;
        }
        const json = encoding.b64decode(payloadPart, 'rawurl', 's');
        return JSON.parse(json);
    } catch (e) {
        return null;
    }
}

export function randomInt(min, max) {
    return min + Math.floor(Math.random() * (max - min + 1));
}

export function pick(arr) {
    return arr[Math.floor(Math.random() * arr.length)];
}

export function mergeTags(base, extra) {
    const result = {};
    let key;
    for (key in base) {
        if (Object.prototype.hasOwnProperty.call(base, key)) {
            result[key] = base[key];
        }
    }
    for (key in extra) {
        if (Object.prototype.hasOwnProperty.call(extra, key)) {
            result[key] = extra[key];
        }
    }
    return result;
}
