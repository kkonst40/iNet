import { apiRequest } from './api.js';

// Аватарки отправителей сообщений. URL берём батчем из svc-profile,
// пока запрос в пути (или если фото нет) показываем первую букву логина.

const AVATAR_BATCH_LIMIT = 100;

const avatarURLs = new Map();
const queuedUserIDs = new Set();
const requestedUserIDs = new Set();
let flushScheduled = false;

export function createSenderAvatar(userID, login) {
    return createAvatar({
        userID,
        label: login,
        className: 'sender-avatar'
    });
}

export function createChatAvatar({ userID, label, isGroup }) {
    return createAvatar({
        userID,
        label,
        className: isGroup ? 'chat-avatar chat-avatar-group' : 'chat-avatar'
    });
}

function createAvatar({ userID, label, className }) {
    const avatar = document.createElement('div');
    avatar.className = className;
    avatar.setAttribute('aria-hidden', 'true');

    const normalizedLabel = (label || '').trim();
    const normalizedUserID = userID ? String(userID) : '';
    const initial = firstLetter(normalizedLabel);

    avatar.dataset.initial = initial;
    if (normalizedLabel) {
        avatar.title = normalizedLabel;
    }

    const colorSeed = normalizedUserID || normalizedLabel;
    if (colorSeed) {
        avatar.style.backgroundColor = avatarColor(colorSeed);
    }

    if (!normalizedUserID) {
        renderInitial(avatar, initial);
        return avatar;
    }

    avatar.dataset.avatarUserId = normalizedUserID;

    const cachedURL = avatarURLs.get(normalizedUserID);
    if (cachedURL === undefined) {
        renderInitial(avatar, initial);
        queueAvatar(normalizedUserID);
    } else {
        renderAvatar(avatar, cachedURL, initial);
    }

    return avatar;
}

function queueAvatar(userID) {
    if (avatarURLs.has(userID) || requestedUserIDs.has(userID) || queuedUserIDs.has(userID)) {
        return;
    }

    queuedUserIDs.add(userID);
    if (!flushScheduled) {
        flushScheduled = true;
        queueMicrotask(flushAvatarQueue);
    }
}

async function flushAvatarQueue() {
    flushScheduled = false;

    const userIDs = [...queuedUserIDs];
    queuedUserIDs.clear();
    if (userIDs.length === 0) {
        return;
    }

    userIDs.forEach(userID => requestedUserIDs.add(userID));

    try {
        for (let i = 0; i < userIDs.length; i += AVATAR_BATCH_LIMIT) {
            await loadAvatars(userIDs.slice(i, i + AVATAR_BATCH_LIMIT));
        }
    } catch (error) {
        // svc-profile мог быть недоступен: оставляем буквы и попробуем
        // подтянуть аватарки при следующем рендере.
        console.warn('avatar load failed', error);
    } finally {
        userIDs.forEach(userID => requestedUserIDs.delete(userID));
        updateRenderedAvatars();

        // Пока шёл запрос, могли прийти сообщения от новых пользователей.
        if (queuedUserIDs.size > 0) {
            flushScheduled = true;
            queueMicrotask(flushAvatarQueue);
        }
    }
}

async function loadAvatars(userIDs) {
    const ids = userIDs.map(encodeURIComponent).join(',');
    const data = await apiRequest(`/api/profile/avatars?ids=${ids}`);
    if (!data || !Array.isArray(data.avatars)) {
        return;
    }

    data.avatars.forEach(item => {
        if (!item || !item.user_id) {
            return;
        }

        const url = typeof item.avatar_url === 'string' && item.avatar_url
            ? item.avatar_url
            : null;
        avatarURLs.set(String(item.user_id), url);
    });
}

function updateRenderedAvatars() {
    document.querySelectorAll('[data-avatar-user-id]').forEach(avatar => {
        const userID = avatar.dataset.avatarUserId;
        if (userID && avatarURLs.has(userID)) {
            renderAvatar(avatar, avatarURLs.get(userID), avatar.dataset.initial);
        }
    });
}

function renderAvatar(avatar, url, initial) {
    if (!url) {
        renderInitial(avatar, initial);
        return;
    }

    const currentImage = avatar.querySelector('img');
    if (currentImage && currentImage.getAttribute('src') === url) {
        return;
    }

    avatar.textContent = '';

    const image = document.createElement('img');
    image.src = url;
    image.alt = '';
    image.loading = 'lazy';
    image.decoding = 'async';
    image.draggable = false;

    // Файл могли удалить между выдачей URL и загрузкой картинки.
    image.addEventListener('error', () => {
        image.remove();
        renderInitial(avatar, initial);
    });

    avatar.appendChild(image);
}

function renderInitial(avatar, initial) {
    avatar.textContent = initial || '?';
}

function firstLetter(login) {
    const chars = Array.from(login);
    return chars.length > 0 ? chars[0].toUpperCase() : '?';
}

// Стабильный цвет кружка, чтобы один и тот же пользователь всегда
// выглядел одинаково, пока у него нет фотографии.
function avatarColor(seed) {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }

    return `hsl(${hash % 360} 52% 46%)`;
}
