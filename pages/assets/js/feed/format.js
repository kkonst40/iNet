const relativeFormatter = new Intl.RelativeTimeFormat('ru', {
    numeric: 'auto',
    style: 'long'
});

const dateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short'
});

const dateWithYearFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
    year: 'numeric'
});

const dateTimeFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
});

const compactNumberFormatter = new Intl.NumberFormat('ru-RU', {
    notation: 'compact',
    maximumFractionDigits: 1
});

export function displayName(user) {
    if (!user) {
        return 'Пользователь';
    }

    return user.nickname
        || user.author_nickname
        || user.login
        || user.author_login
        || 'Пользователь';
}

export function loginHandle(login) {
    return login ? `@${login}` : '';
}

export function userPageURL(userID) {
    return userID ? `/user.html?id=${encodeURIComponent(userID)}` : '/user.html';
}

export function formatRelativeTime(isoTime, now = Date.now()) {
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

export function formatDateTime(isoTime) {
    const timestamp = Date.parse(isoTime);
    return Number.isNaN(timestamp) ? '' : dateTimeFormatter.format(new Date(timestamp));
}

export function formatCount(value) {
    const number = Number(value) || 0;
    if (Math.abs(number) < 1000) {
        return String(number);
    }

    return compactNumberFormatter.format(number);
}

export function plural(number, one, few, many) {
    const value = Math.abs(number) % 100;
    const lastDigit = value % 10;

    if (value > 10 && value < 20) {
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
