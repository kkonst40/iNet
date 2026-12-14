import { getAvatars } from './api.js';

// Аватарки авторов. URL берём батчем из svc-profile, пока запрос в пути
// (или если фото нет) показываем первую букву имени.

const BATCH_SIZE = 100;

const avatarURLs = new Map();
const queuedUserIDs = new Set();
const requestedUserIDs = new Set();
let flushScheduled = false;

export function primeAvatar(userID, url) {
    const id = userID ? String(userID) : '';
    if (!id) {
        return;
    }

    avatarURLs.set(id, url || null);
    updateRenderedAvatars();
}

export function createAvatar(userID, label, className = '') {
    const avatar = document.createElement('div');
    avatar.className = className ? `avatar ${className}` : 'avatar';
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
        avatar.textContent = initial;
        return avatar;
    }

    avatar.dataset.avatarUserId = normalizedUserID;

    if (avatarURLs.has(normalizedUserID)) {
        renderAvatar(avatar, avatarURLs.get(normalizedUserID), initial);
    } else {
        avatar.textContent = initial;
        queueAvatar(normalizedUserID);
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
        for (let i = 0; i < userIDs.length; i += BATCH_SIZE) {
            await loadAvatars(userIDs.slice(i, i + BATCH_SIZE));
        }
    } catch (error) {
        // svc-profile мог быть недоступен: оставляем буквы и попробуем
        // подтянуть аватарки при следующем рендере.
        console.warn('avatar load failed', error);
    } finally {
        userIDs.forEach(userID => requestedUserIDs.delete(userID));
        updateRenderedAvatars();

        if (queuedUserIDs.size > 0) {
            flushScheduled = true;
            queueMicrotask(flushAvatarQueue);
        }
    }
}

async function loadAvatars(userIDs) {
    const data = await getAvatars(userIDs);
    const avatars = data && Array.isArray(data.avatars) ? data.avatars : [];
    const seen = new Set();

    avatars.forEach(item => {
        if (!item || !item.user_id) {
            return;
        }

        const userID = String(item.user_id);
        seen.add(userID);
        avatarURLs.set(userID, typeof item.avatar_url === 'string' && item.avatar_url
            ? item.avatar_url
            : null);
    });

    userIDs.forEach(userID => {
        if (!seen.has(userID)) {
            avatarURLs.set(userID, null);
        }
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

function firstLetter(label) {
    const chars = Array.from(label || '');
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
