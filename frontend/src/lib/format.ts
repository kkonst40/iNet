export const relativeFormatter = new Intl.RelativeTimeFormat('ru', {
    numeric: 'auto',
    style: 'long',
});

const dateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
});

const dateWithYearFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
});

const dateTimeFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
});

const compactNumberFormatter = new Intl.NumberFormat('ru-RU', {
    notation: 'compact',
    maximumFractionDigits: 1,
});

export interface NamedUser {
    nickname?: string | null;
    author_nickname?: string | null;
    login?: string | null;
    author_login?: string | null;
}

export function displayName(user: NamedUser | null | undefined): string {
    if (!user) {
        return 'Пользователь';
    }

    return user.nickname
        || user.author_nickname
        || user.login
        || user.author_login
        || 'Пользователь';
}

export function loginHandle(login: string | null | undefined): string {
    return login ? `@${login}` : '';
}

export function userPageURL(userID: string | number | null | undefined): string {
    return userID ? `/user.html?id=${encodeURIComponent(String(userID))}` : '/user.html';
}

export function formatRelativeTime(isoTime: string | null | undefined, now = Date.now()): string {
    if (!isoTime) {
        return '';
    }

    const timestamp = Date.parse(isoTime);
    if (Number.isNaN(timestamp)) {
        return '';
    }

    const seconds = Math.round((timestamp - now) / 1000);
    if (seconds >= -45) {
        return 'только что';
    }

    const minutes = Math.round(seconds / 60);
    if (minutes >= -59) {
        return relativeFormatter.format(minutes, 'minute');
    }

    const hours = Math.round(minutes / 60);
    if (hours >= -23) {
        return relativeFormatter.format(hours, 'hour');
    }

    const days = Math.round(hours / 24);
    if (days >= -6) {
        return relativeFormatter.format(days, 'day');
    }

    const date = new Date(timestamp);
    return date.getFullYear() === new Date(now).getFullYear()
        ? dateFormatter.format(date)
        : dateWithYearFormatter.format(date);
}

export function formatDateTime(isoTime: string | null | undefined): string {
    if (!isoTime) {
        return '';
    }

    const timestamp = Date.parse(isoTime);
    return Number.isNaN(timestamp) ? '' : dateTimeFormatter.format(new Date(timestamp));
}

export function formatCount(value: number | string | null | undefined): string {
    const number = Number(value) || 0;
    if (Math.abs(number) < 1000) {
        return String(number);
    }

    return compactNumberFormatter.format(number);
}

export function plural(number: number, one: string, few: string, many: string): string {
    const value = Math.abs(number) % 100;
    const lastDigit = value % 10;

    if (value > 10 && value < 19) {
        return many;
    }
    if (lastDigit > 1 && lastDigit < 5) {
        return few;
    }
    if (lastDigit === 1) {
        return one;
    }

    return many;
}

export function firstLetter(value: string | null | undefined): string {
    const chars = Array.from(value || '');
    return chars.length > 0 ? chars[0].toUpperCase() : '?';
}

export function seedColor(seed: string, saturation = 52, lightness = 46): string {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + (char.codePointAt(0) || 0)) >>> 0;
    }

    return `hsl(${hash % 360} ${saturation}% ${lightness}%)`;
}

export function avatarColor(seed: string): string {
    return seedColor(seed, 52, 46);
}

export function authorColor(seed: string): string {
    return seedColor(seed, 38, 36);
}

export function groupColor(seed: string): string {
    return seedColor(seed, 38, 36);
}

export function todayISO(): string {
    const now = new Date();
    const local = new Date(now.getTime() - now.getTimezoneOffset() * 60000);
    return local.toISOString().slice(0, 10);
}
