const PHOTO_MAX_BYTES = 5 * 1024 * 1024;
const BIO_MAX_CHARS = 500;
const CROP_CANVAS_SIZE = 640;
const CROP_OUTPUT_SIZE = 512;
const CROP_MIN_ZOOM = 1;
const CROP_MAX_ZOOM = 4;
const PHOTO_TYPES = new Set([
    'image/jpeg',
    'image/png',
    'image/webp',
    'image/gif'
]);
const LOGIN_PATTERN = /^[A-Za-z0-9_]{5,20}$/;
const PASSWORD_PATTERN = /^[A-Za-z0-9_!@#$%^&*()]{8,32}$/;
const SERVER_MESSAGES = {
    'Invalid image': 'Не удалось обработать изображение.',
    'Image is too large': 'Изображение слишком большое.',
    'Photo too large': 'Файл больше 5 МиБ.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG, WebP и GIF.',
    'Invalid login': 'Некорректный логин.',
    'Invalid current password': 'Неверный пароль.',
    'Invalid password': 'Пароль не соответствует требованиям.',
    'Login already taken': 'Этот логин уже занят.',
    'User not found': 'Пользователь не найден.',
    'Internal server error': 'Внутренняя ошибка сервера.'
};

const elements = {
    avatarPreview: document.getElementById('avatar-preview'),
    choosePhotoBtn: document.getElementById('choose-photo-btn'),
    deletePhotoBtn: document.getElementById('delete-photo-btn'),
    photoInput: document.getElementById('photo-input'),
    photoStatus: document.getElementById('photo-status'),
    profileForm: document.getElementById('profile-form'),
    profileLogin: document.getElementById('profile-login'),
    nickname: document.getElementById('profile-nickname'),
    bio: document.getElementById('profile-bio'),
    bioCounter: document.getElementById('bio-counter'),
    birthDate: document.getElementById('profile-birth-date'),
    profileSubmit: document.getElementById('profile-submit'),
    profileStatus: document.getElementById('profile-status'),
    loginForm: document.getElementById('login-form'),
    accountLogin: document.getElementById('account-login'),
    accountPassword: document.getElementById('account-login-password'),
    loginSubmit: document.getElementById('login-submit'),
    loginStatus: document.getElementById('login-status'),
    passwordForm: document.getElementById('password-form'),
    currentPassword: document.getElementById('current-password'),
    newPassword: document.getElementById('new-password'),
    confirmPassword: document.getElementById('confirm-password'),
    passwordSubmit: document.getElementById('password-submit'),
    passwordStatus: document.getElementById('password-status'),
    cropModal: document.getElementById('crop-modal'),
    cropViewport: document.getElementById('crop-viewport'),
    cropCanvas: document.getElementById('crop-canvas'),
    cropZoom: document.getElementById('crop-zoom'),
    cropApply: document.getElementById('crop-apply'),
    cropCancel: document.getElementById('crop-cancel'),
    cropStatus: document.getElementById('crop-status')
};

let profile = null;
let pendingLogin = null;
let previewObjectURL = null;
let photoBusy = false;

const crop = {
    file: null,
    image: null,
    objectURL: null,
    baseScale: 1,
    zoom: 1,
    offsetX: 0,
    offsetY: 0,
    dragging: false,
    lastClientX: 0,
    lastClientY: 0,
    busy: false
};

init();

function init() {
    elements.birthDate.max = todayISO();
    elements.bio.addEventListener('input', updateBioCounter);
    elements.nickname.addEventListener('input', () => {
        elements.nickname.setCustomValidity('');
    });
    elements.profileForm.addEventListener('submit', onProfileSubmit);
    elements.loginForm.addEventListener('submit', onLoginSubmit);
    elements.passwordForm.addEventListener('submit', onPasswordSubmit);
    elements.choosePhotoBtn.addEventListener('click', () => elements.photoInput.click());
    elements.photoInput.addEventListener('change', onPhotoSelected);
    elements.deletePhotoBtn.addEventListener('click', onDeletePhoto);
    elements.cropCancel.addEventListener('click', closeCropModal);
    elements.cropApply.addEventListener('click', applyCrop);
    elements.cropZoom.addEventListener('input', () => setCropZoom(Number(elements.cropZoom.value)));
    elements.cropModal.addEventListener('click', event => {
        if (event.target === elements.cropModal) {
            closeCropModal();
        }
    });
    document.addEventListener('keydown', event => {
        if (event.key === 'Escape' && isCropOpen()) {
            closeCropModal();
        }
    });
    elements.cropViewport.addEventListener('pointerdown', onCropPointerDown);
    elements.cropViewport.addEventListener('pointermove', onCropPointerMove);
    elements.cropViewport.addEventListener('pointerup', endCropDrag);
    elements.cropViewport.addEventListener('pointercancel', endCropDrag);
    elements.cropViewport.addEventListener('wheel', onCropWheel, { passive: false });

    updateBioCounter();
    updatePhotoButtons();

    loadProfile().catch(error => {
        console.warn('load profile failed', error);
        setStatus(elements.profileStatus, 'Не удалось загрузить профиль.', 'error');
    });
}

async function loadProfile() {
    setStatus(elements.profileStatus, 'Загрузка профиля…', 'pending');

    const response = await window.auth.apiFetch('/api/profile/me');
    if (!response.ok) {
        throw new Error(await readError(response));
    }

    applyProfile(await response.json());
    setStatus(elements.profileStatus, '', '');
}

function applyProfile(data) {
    profile = data;

    // После смены логина Kafka обновляет копию в svc-profile не мгновенно.
    // Не даём старому значению из следующего ответа перетереть новый логин.
    if (pendingLogin && profile.login !== pendingLogin) {
        profile.login = pendingLogin;
    } else if (pendingLogin && profile.login === pendingLogin) {
        pendingLogin = null;
    }

    elements.profileLogin.value = profile.login || '';
    elements.accountLogin.value = profile.login || '';
    elements.nickname.value = profile.nickname || '';
    elements.bio.value = profile.bio || '';
    elements.birthDate.value = profile.birth_date || '';
    document.title = 'Настройки профиля — iNet';

    renderAvatar(profile.avatar_url, profile.nickname || profile.login);
    updateBioCounter();
    updatePhotoButtons();
    notifyProfileUpdated();
}

function notifyProfileUpdated() {
    if (!profile) {
        return;
    }

    window.dispatchEvent(new CustomEvent('profile:updated', { detail: profile }));
}

async function onPhotoSelected() {
    const file = elements.photoInput.files && elements.photoInput.files[0];
    elements.photoInput.value = '';
    if (!file || !profile) {
        return;
    }

    if (file.size > PHOTO_MAX_BYTES) {
        setStatus(elements.photoStatus, 'Файл больше 5 МиБ.', 'error');
        return;
    }
    if (file.type && !PHOTO_TYPES.has(file.type)) {
        setStatus(elements.photoStatus, 'Поддерживаются JPEG, PNG, WebP и GIF.', 'error');
        return;
    }

    setStatus(elements.photoStatus, '', '');
    await openCropModal(file);
}

async function uploadPhoto(file) {
    showPhotoPreview(file);
    photoBusy = true;
    updatePhotoButtons();
    setStatus(elements.photoStatus, 'Загрузка фото…', 'pending');

    try {
        const formData = new FormData();
        formData.append('photo', file);

        const response = await window.auth.apiFetch('/api/profile/me/photo', {
            method: 'POST',
            body: formData
        });
        if (!response.ok) {
            throw new Error(await readError(response));
        }

        const data = await response.json();
        profile.photo_url = data.photo_url;
        profile.avatar_url = data.avatar_url;

        renderAvatar(profile.avatar_url, profile.nickname || profile.login);
        notifyProfileUpdated();
        setStatus(elements.photoStatus, 'Фото обновлено.', 'success');
    } catch (error) {
        console.warn('upload photo failed', error);
        renderAvatar(profile.avatar_url, profile.nickname || profile.login);
        setStatus(elements.photoStatus, error.message || 'Не удалось загрузить фото.', 'error');
    } finally {
        photoBusy = false;
        updatePhotoButtons();
    }
}

async function openCropModal(file) {
    resetCropState();

    const objectURL = URL.createObjectURL(file);
    try {
        const image = await loadImage(objectURL);

        crop.file = file;
        crop.image = image;
        crop.objectURL = objectURL;
        crop.baseScale = Math.max(
            CROP_CANVAS_SIZE / image.naturalWidth,
            CROP_CANVAS_SIZE / image.naturalHeight
        );
        crop.zoom = 1;
        crop.offsetX = (CROP_CANVAS_SIZE - image.naturalWidth * crop.baseScale) / 2;
        crop.offsetY = (CROP_CANVAS_SIZE - image.naturalHeight * crop.baseScale) / 2;
        clampCropOffsets();

        elements.cropZoom.value = String(CROP_MIN_ZOOM);
        setStatus(elements.cropStatus, '', '');
        elements.cropApply.disabled = false;
        elements.cropCancel.disabled = false;
        elements.cropModal.classList.add('active');
        elements.cropModal.setAttribute('aria-hidden', 'false');
        document.body.style.overflow = 'hidden';
        drawCrop();
    } catch (error) {
        URL.revokeObjectURL(objectURL);
        setStatus(elements.photoStatus, error.message || 'Не удалось открыть изображение.', 'error');
    }
}

function closeCropModal() {
    if (crop.busy) {
        return;
    }

    hideCropModal();
}

function hideCropModal() {
    elements.cropModal.classList.remove('active');
    elements.cropModal.setAttribute('aria-hidden', 'true');
    document.body.style.overflow = '';
    resetCropState();
}

function resetCropState() {
    if (crop.objectURL) {
        URL.revokeObjectURL(crop.objectURL);
    }

    crop.file = null;
    crop.image = null;
    crop.objectURL = null;
    crop.baseScale = 1;
    crop.zoom = 1;
    crop.offsetX = 0;
    crop.offsetY = 0;
    crop.dragging = false;
    crop.busy = false;
    elements.cropViewport.classList.remove('dragging');
}

async function applyCrop() {
    if (!crop.image || crop.busy) {
        return;
    }

    crop.busy = true;
    elements.cropApply.disabled = true;
    elements.cropCancel.disabled = true;
    setStatus(elements.cropStatus, 'Подготовка фото…', 'pending');

    try {
        const file = await createCroppedFile();
        hideCropModal();
        await uploadPhoto(file);
    } catch (error) {
        console.warn('crop photo failed', error);
        setStatus(elements.cropStatus, error.message || 'Не удалось подготовить фото.', 'error');
    } finally {
        crop.busy = false;
        elements.cropApply.disabled = false;
        elements.cropCancel.disabled = false;
    }
}

function createCroppedFile() {
    const scale = crop.baseScale * crop.zoom;
    const sourceSize = CROP_CANVAS_SIZE / scale;
    const sourceX = clamp(
        -crop.offsetX / scale,
        0,
        Math.max(0, crop.image.naturalWidth - sourceSize)
    );
    const sourceY = clamp(
        -crop.offsetY / scale,
        0,
        Math.max(0, crop.image.naturalHeight - sourceSize)
    );

    const output = document.createElement('canvas');
    output.width = CROP_OUTPUT_SIZE;
    output.height = CROP_OUTPUT_SIZE;

    const context = output.getContext('2d');
    context.imageSmoothingEnabled = true;
    context.imageSmoothingQuality = 'high';
    context.drawImage(
        crop.image,
        sourceX,
        sourceY,
        sourceSize,
        sourceSize,
        0,
        0,
        CROP_OUTPUT_SIZE,
        CROP_OUTPUT_SIZE
    );

    const mime = crop.file && crop.file.type === 'image/jpeg' ? 'image/jpeg' : 'image/png';
    const quality = mime === 'image/jpeg' ? 0.92 : undefined;

    return new Promise((resolve, reject) => {
        output.toBlob(blob => {
            if (!blob) {
                reject(new Error('Не удалось подготовить фото.'));
                return;
            }

            const extension = mime === 'image/jpeg' ? 'jpg' : 'png';
            resolve(new File([blob], `avatar.${extension}`, { type: mime }));
        }, mime, quality);
    });
}

function loadImage(url) {
    return new Promise((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve(image);
        image.onerror = () => reject(new Error('Не удалось открыть изображение.'));
        image.src = url;
    });
}

function drawCrop() {
    const canvas = elements.cropCanvas;
    const context = canvas.getContext('2d');
    context.clearRect(0, 0, CROP_CANVAS_SIZE, CROP_CANVAS_SIZE);

    if (!crop.image) {
        return;
    }

    const scale = crop.baseScale * crop.zoom;
    context.imageSmoothingEnabled = true;
    context.imageSmoothingQuality = 'high';
    context.drawImage(
        crop.image,
        crop.offsetX,
        crop.offsetY,
        crop.image.naturalWidth * scale,
        crop.image.naturalHeight * scale
    );
}

function clampCropOffsets() {
    if (!crop.image) {
        return;
    }

    const scale = crop.baseScale * crop.zoom;
    const width = crop.image.naturalWidth * scale;
    const height = crop.image.naturalHeight * scale;

    crop.offsetX = clamp(crop.offsetX, CROP_CANVAS_SIZE - width, 0);
    crop.offsetY = clamp(crop.offsetY, CROP_CANVAS_SIZE - height, 0);
}

function setCropZoom(value) {
    if (!crop.image) {
        return;
    }

    const nextZoom = clamp(value, CROP_MIN_ZOOM, CROP_MAX_ZOOM);
    if (Math.abs(nextZoom - crop.zoom) < 0.0001) {
        elements.cropZoom.value = String(nextZoom);
        return;
    }

    const center = CROP_CANVAS_SIZE / 2;
    const oldScale = crop.baseScale * crop.zoom;
    const sourceX = (center - crop.offsetX) / oldScale;
    const sourceY = (center - crop.offsetY) / oldScale;

    crop.zoom = nextZoom;
    const newScale = crop.baseScale * crop.zoom;
    crop.offsetX = center - sourceX * newScale;
    crop.offsetY = center - sourceY * newScale;
    clampCropOffsets();

    elements.cropZoom.value = String(nextZoom);
    drawCrop();
}

function onCropPointerDown(event) {
    if (!crop.image || crop.busy || event.button !== 0) {
        return;
    }

    crop.dragging = true;
    crop.lastClientX = event.clientX;
    crop.lastClientY = event.clientY;
    elements.cropViewport.setPointerCapture(event.pointerId);
    elements.cropViewport.classList.add('dragging');
    event.preventDefault();
}

function onCropPointerMove(event) {
    if (!crop.dragging) {
        return;
    }

    const rect = elements.cropViewport.getBoundingClientRect();
    const scaleX = CROP_CANVAS_SIZE / rect.width;
    const scaleY = CROP_CANVAS_SIZE / rect.height;

    crop.offsetX += (event.clientX - crop.lastClientX) * scaleX;
    crop.offsetY += (event.clientY - crop.lastClientY) * scaleY;
    crop.lastClientX = event.clientX;
    crop.lastClientY = event.clientY;

    clampCropOffsets();
    drawCrop();
    event.preventDefault();
}

function endCropDrag(event) {
    if (!crop.dragging) {
        return;
    }

    crop.dragging = false;
    elements.cropViewport.classList.remove('dragging');
    if (elements.cropViewport.hasPointerCapture(event.pointerId)) {
        elements.cropViewport.releasePointerCapture(event.pointerId);
    }
}

function onCropWheel(event) {
    if (!isCropOpen() || !crop.image || crop.busy) {
        return;
    }

    event.preventDefault();
    const factor = event.deltaY < 0 ? 1.1 : 1 / 1.1;
    setCropZoom(crop.zoom * factor);
}

function isCropOpen() {
    return elements.cropModal.classList.contains('active');
}

function clamp(value, min, max) {
    return Math.min(max, Math.max(min, value));
}

async function onDeletePhoto() {
    if (!profile || photoBusy) {
        return;
    }
    if (!confirm('Удалить фото профиля?')) {
        return;
    }

    photoBusy = true;
    updatePhotoButtons();
    setStatus(elements.photoStatus, 'Удаление фото…', 'pending');

    try {
        const response = await window.auth.apiFetch('/api/profile/me/photo', {
            method: 'DELETE'
        });
        if (!response.ok) {
            throw new Error(await readError(response));
        }

        profile.photo_url = null;
        profile.avatar_url = null;
        renderAvatar(null, profile.nickname || profile.login);
        notifyProfileUpdated();
        setStatus(elements.photoStatus, 'Фото удалено.', 'success');
    } catch (error) {
        console.warn('delete photo failed', error);
        setStatus(elements.photoStatus, error.message || 'Не удалось удалить фото.', 'error');
    } finally {
        photoBusy = false;
        updatePhotoButtons();
    }
}

async function onProfileSubmit(event) {
    event.preventDefault();
    if (!profile) {
        return;
    }

    const nickname = elements.nickname.value.trim();
    if (!nickname) {
        elements.nickname.setCustomValidity('Никнейм не может быть пустым.');
        elements.nickname.reportValidity();
        return;
    }
    elements.nickname.setCustomValidity('');

    elements.profileSubmit.disabled = true;
    setStatus(elements.profileStatus, 'Сохранение…', 'pending');

    try {
        const response = await window.auth.apiFetch('/api/profile/me', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                nickname,
                bio: elements.bio.value.trim(),
                birth_date: elements.birthDate.value
            })
        });
        if (!response.ok) {
            throw new Error(await readError(response));
        }

        applyProfile(await response.json());
        setStatus(elements.profileStatus, 'Профиль сохранён.', 'success');
    } catch (error) {
        console.warn('update profile failed', error);
        setStatus(elements.profileStatus, error.message || 'Не удалось сохранить профиль.', 'error');
    } finally {
        elements.profileSubmit.disabled = false;
    }
}

async function onLoginSubmit(event) {
    event.preventDefault();
    if (!profile) {
        return;
    }

    const login = elements.accountLogin.value.trim();
    if (!LOGIN_PATTERN.test(login)) {
        setStatus(elements.loginStatus, 'Логин должен содержать 5–20 символов: латиницу, цифры и «_».', 'error');
        return;
    }
    if (login === profile.login) {
        setStatus(elements.loginStatus, 'Логин не изменился.', 'pending');
        return;
    }

    const password = elements.accountPassword.value;
    if (!password) {
        setStatus(elements.loginStatus, 'Введите текущий пароль.', 'error');
        elements.accountPassword.focus();
        return;
    }

    elements.loginSubmit.disabled = true;
    setStatus(elements.loginStatus, 'Сохранение…', 'pending');

    try {
        const response = await window.auth.apiFetch('/api/sso/updatelogin', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ login, password })
        });

        if (!response.ok) {
            const message = await readError(response);
            if (response.status === 409) {
                throw new Error('Этот логин уже занят.');
            }
            if (response.status === 403) {
                throw new Error('Неверный пароль.');
            }
            if (response.status === 422) {
                throw new Error('Логин не соответствует требованиям.');
            }
            throw new Error(message || 'Не удалось изменить логин.');
        }

        pendingLogin = login;
        profile.login = login;
        elements.profileLogin.value = login;
        elements.accountLogin.value = login;
        elements.accountPassword.value = '';
        notifyProfileUpdated();

        // В access-token записан старый userName; обновляем его сразу.
        await refreshAccessToken();
        setStatus(
            elements.loginStatus,
            'Логин изменён. В других сервисах он обновится в течение нескольких секунд.',
            'success'
        );
    } catch (error) {
        console.warn('update login failed', error);
        setStatus(elements.loginStatus, error.message || 'Не удалось изменить логин.', 'error');
    } finally {
        elements.loginSubmit.disabled = false;
    }
}

async function onPasswordSubmit(event) {
    event.preventDefault();
    if (!profile) {
        return;
    }

    const currentPassword = elements.currentPassword.value;
    const password = elements.newPassword.value;
    const confirmation = elements.confirmPassword.value;

    if (!currentPassword) {
        setStatus(elements.passwordStatus, 'Введите текущий пароль.', 'error');
        elements.currentPassword.focus();
        return;
    }
    if (!PASSWORD_PATTERN.test(password)) {
        setStatus(
            elements.passwordStatus,
            'Пароль должен содержать 8–32 символа: латиницу, цифры и _!@#$%^&*().',
            'error'
        );
        return;
    }
    if (password !== confirmation) {
        setStatus(elements.passwordStatus, 'Пароли не совпадают.', 'error');
        return;
    }

    elements.passwordSubmit.disabled = true;
    setStatus(elements.passwordStatus, 'Сохранение…', 'pending');

    try {
        const response = await window.auth.apiFetch('/api/sso/updatepassword', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                current_password: currentPassword,
                new_password: password
            })
        });

        if (!response.ok) {
            const message = await readError(response);
            if (response.status === 403) {
                throw new Error('Неверный текущий пароль.');
            }
            if (response.status === 422) {
                throw new Error('Пароль не соответствует требованиям.');
            }
            throw new Error(message || 'Не удалось изменить пароль.');
        }

        elements.passwordForm.reset();
        setStatus(elements.passwordStatus, 'Пароль изменён.', 'success');
    } catch (error) {
        console.warn('update password failed', error);
        setStatus(elements.passwordStatus, error.message || 'Не удалось изменить пароль.', 'error');
    } finally {
        elements.passwordSubmit.disabled = false;
    }
}

async function refreshAccessToken() {
    try {
        await window.auth.refreshOnce();
    } catch (error) {
        // auth сам уведёт на страницу логина, если сессия уже мертва.
        console.warn('refresh access token failed', error);
    }
}

function showPhotoPreview(file) {
    clearPreviewObjectURL();
    previewObjectURL = URL.createObjectURL(file);
    setAvatarContents(previewObjectURL, profile ? (profile.nickname || profile.login) : '');
}

function renderAvatar(url, login) {
    clearPreviewObjectURL();
    setAvatarContents(url, login);
}

function setAvatarContents(url, login) {
    const avatar = elements.avatarPreview;
    const label = login || '';
    avatar.style.backgroundColor = avatarColor(label);
    avatar.textContent = '';

    if (!url) {
        avatar.textContent = firstLetter(label);
        return;
    }

    const image = document.createElement('img');
    image.src = url;
    image.alt = 'Аватар';
    image.addEventListener('error', () => {
        image.remove();
        avatar.textContent = firstLetter(label);
    });
    avatar.appendChild(image);
}

function clearPreviewObjectURL() {
    if (previewObjectURL) {
        URL.revokeObjectURL(previewObjectURL);
        previewObjectURL = null;
    }
}

function updatePhotoButtons() {
    elements.choosePhotoBtn.disabled = photoBusy || !profile;
    elements.deletePhotoBtn.disabled = photoBusy
        || !profile
        || (!profile.photo_url && !profile.avatar_url);
}

function updateBioCounter() {
    const length = Array.from(elements.bio.value).length;
    elements.bioCounter.textContent = `${length} / ${BIO_MAX_CHARS}`;
}

function setStatus(element, text, kind) {
    element.textContent = text;
    element.className = 'status' + (kind ? ` ${kind}` : '');
}

async function readError(response) {
    let text = '';
    try {
        text = await response.text();
    } catch (error) {
        console.warn('read error body failed', error);
    }

    text = text.trim();
    if (!text) {
        return `Ошибка ${response.status}`;
    }

    let message = text;
    try {
        const data = JSON.parse(text);
        message = data.message || text;
    } catch (error) {
        // SSO отвечает обычным текстом.
    }

    return SERVER_MESSAGES[message] || message;
}

function todayISO() {
    const now = new Date();
    const local = new Date(now.getTime() - now.getTimezoneOffset() * 60000);
    return local.toISOString().slice(0, 10);
}

function firstLetter(login) {
    const chars = Array.from(login);
    return chars.length > 0 ? chars[0].toUpperCase() : '?';
}

function avatarColor(seed) {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }

    return `hsl(${hash % 360} 52% 46%)`;
}
