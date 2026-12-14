import { state } from './state.js';

const MAX_ATTACHMENTS = 5;
const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024;
const IMAGE_TYPES = new Set(['image/jpeg', 'image/jpg', 'image/png', 'image/webp']);

const SERVER_MESSAGES = {
    'Media not found': 'Файл не найден.',
    'File too large': 'Файл больше 10 МБ.',
    'Photo too large': 'Файл больше 10 МБ.',
    'Unsupported file type': 'Этот формат файла не поддерживается.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG и WebP.',
    'Invalid image': 'Не удалось прочитать изображение.',
    'Image dimensions exceed limits': 'Изображение слишком большое по размерам.',
    'Storage unavailable': 'Хранилище временно недоступно.',
    'Invalid request': 'Некорректный запрос.'
};

const elements = {
    button: document.getElementById('chat-attach-btn'),
    input: document.getElementById('chat-attach-input'),
    preview: document.getElementById('attachment-preview'),
    status: document.getElementById('attachment-status'),
    inputArea: document.getElementById('input-area'),
    textInput: document.getElementById('msg-input')
};

let pending = [];
let pendingSeq = 0;
let enabled = true;
let thumbObserver = null;
let cache = new Map();
let lightbox = null;
let lightboxItems = [];
let lightboxIndex = 0;
let lightboxPreviousFocus = null;

export function initAttachments() {
    if (!elements.button || !elements.input) {
        return;
    }

    elements.button.addEventListener('click', () => {
        if (enabled) {
            elements.input.click();
        }
    });
    elements.input.addEventListener('change', () => {
        addFiles(elements.input.files);
        elements.input.value = '';
    });

    if (elements.inputArea) {
        elements.inputArea.addEventListener('dragover', event => {
            if (!event.dataTransfer?.types.includes('Files')) {
                return;
            }
            event.preventDefault();
            elements.inputArea.classList.add('drag-over');
        });
        elements.inputArea.addEventListener('dragleave', event => {
            if (!elements.inputArea.contains(event.relatedTarget)) {
                elements.inputArea.classList.remove('drag-over');
            }
        });
        elements.inputArea.addEventListener('drop', event => {
            if (!event.dataTransfer?.files?.length) {
                return;
            }
            event.preventDefault();
            elements.inputArea.classList.remove('drag-over');
            addFiles(event.dataTransfer.files);
        });
    }

    if (elements.textInput) {
        elements.textInput.addEventListener('paste', event => {
            const files = Array.from(event.clipboardData?.files || []);
            if (files.length === 0) {
                return;
            }
            event.preventDefault();
            addFiles(files);
        });
    }

    renderPreview();
    setAttachmentEnabled(true);
}

export function setAttachmentEnabled(nextEnabled) {
    enabled = nextEnabled;

    if (elements.button) {
        elements.button.hidden = !enabled;
    }
    if (elements.input) {
        elements.input.disabled = !enabled;
    }
    if (!enabled) {
        clearPendingAttachments({ deleteUploads: true });
    }
}

export function getReadyAttachmentIDs() {
    return pending.filter(item => item.status === 'ready' && item.id).map(item => item.id);
}

export function hasUploadingAttachments() {
    return pending.some(item => item.status === 'uploading');
}

export function hasFailedAttachments() {
    return pending.some(item => item.status === 'error');
}

export function clearPendingAttachments({ deleteUploads = true } = {}) {
    for (const item of pending) {
        item.removed = true;
        revokePreview(item);
        if (deleteUploads && item.id) {
            deleteUpload(item.id).catch(error => {
                console.warn('delete pending attachment failed', error);
            });
        }
    }

    pending = [];
    renderPreview();
    setAttachmentStatus('', '');
}

export function resetAttachments() {
    clearPendingAttachments({ deleteUploads: true });
    revokeAttachmentCache();
}

function addFiles(fileList) {
    if (!enabled || !state.currentChatId) {
        return;
    }

    const files = Array.from(fileList || []);
    if (files.length === 0) {
        return;
    }

    const freeSlots = MAX_ATTACHMENTS - pending.length;
    if (freeSlots <= 0) {
        setAttachmentStatus(`Можно прикрепить не более ${MAX_ATTACHMENTS} файлов.`, 'error');
        return;
    }

    let accepted = 0;
    for (const file of files) {
        if (accepted >= freeSlots) {
            setAttachmentStatus(`Можно прикрепить не более ${MAX_ATTACHMENTS} файлов.`, 'error');
            break;
        }
        if (file.size === 0) {
            setAttachmentStatus(`Файл «${file.name || 'без имени'}» пустой.`, 'error');
            continue;
        }
        if (file.size > MAX_ATTACHMENT_BYTES) {
            setAttachmentStatus(`Файл «${file.name || 'без имени'}» больше 10 МБ.`, 'error');
            continue;
        }

        const isImage = IMAGE_TYPES.has(file.type);
        const item = {
            key: ++pendingSeq,
            file,
            kind: isImage ? 'image' : 'document',
            fileName: file.name || 'file',
            previewURL: isImage ? URL.createObjectURL(file) : '',
            status: 'uploading',
            removed: false
        };
        pending.push(item);
        accepted++;
        void uploadAttachment(item);
    }

    if (accepted > 0) {
        setAttachmentStatus('', '');
    }
    renderPreview();
}

async function uploadAttachment(item) {
    try {
        const asset = await uploadFile(item.file);
        if (item.removed) {
            if (asset?.id) {
                deleteUpload(asset.id).catch(error => {
                    console.warn('delete removed attachment failed', error);
                });
            }
            return;
        }

        item.id = asset.id;
        item.kind = asset.kind || item.kind;
        item.fileName = asset.file_name || item.fileName;
        item.width = asset.width;
        item.height = asset.height;
        item.status = 'ready';
    } catch (error) {
        if (item.removed) {
            return;
        }

        item.status = 'error';
        item.error = error.message || 'Не удалось загрузить файл.';
        setAttachmentStatus(item.error, 'error');
    } finally {
        renderPreview();
    }
}

async function uploadFile(file) {
    const formData = new FormData();
    formData.append('file', file, file.name);

    const response = await window.auth.apiFetch('/api/media/uploads?purpose=chat', {
        method: 'POST',
        body: formData
    });

    if (!response.ok) {
        throw new Error(await readErrorMessage(response));
    }

    return response.json();
}

async function deleteUpload(mediaID) {
    const response = await window.auth.apiFetch(
        `/api/media/uploads/${encodeURIComponent(mediaID)}`,
        { method: 'DELETE' }
    );

    if (!response.ok && response.status !== 404) {
        throw new Error(await readErrorMessage(response));
    }
}

function removeAttachment(item) {
    item.removed = true;
    revokePreview(item);

    if (item.id) {
        deleteUpload(item.id).catch(error => {
            console.warn('delete attachment failed', error);
        });
    }

    pending = pending.filter(candidate => candidate !== item);
    if (!pending.some(candidate => candidate.status === 'error')) {
        setAttachmentStatus('', '');
    }
    renderPreview();
}

function renderPreview() {
    if (!elements.preview) {
        return;
    }

    elements.preview.replaceChildren();
    elements.preview.hidden = pending.length === 0;

    for (const item of pending) {
        const isDocument = item.kind === 'document';
        const card = document.createElement('div');
        card.className = `chat-attachment ${isDocument ? 'document' : ''} ${item.status}`;

        if (isDocument) {
            const badge = document.createElement('span');
            badge.className = 'chat-attachment-ext';
            badge.textContent = fileExtension(item.fileName);

            const name = document.createElement('span');
            name.className = 'chat-attachment-name';
            name.textContent = item.fileName;
            name.title = item.fileName;

            card.append(badge, name);
        } else {
            const image = document.createElement('img');
            image.src = item.previewURL;
            image.alt = '';
            card.appendChild(image);
        }

        const remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'chat-attachment-remove';
        remove.setAttribute('aria-label', 'Удалить файл');
        remove.textContent = '×';
        remove.addEventListener('click', () => removeAttachment(item));
        card.appendChild(remove);

        if (item.status === 'uploading') {
            const status = document.createElement('span');
            status.className = 'chat-attachment-state';
            status.textContent = 'Загрузка…';
            card.appendChild(status);
        } else if (item.status === 'error') {
            card.title = item.error || 'Ошибка загрузки';
            const status = document.createElement('span');
            status.className = 'chat-attachment-state error';
            status.textContent = 'Ошибка';
            card.appendChild(status);
        }

        elements.preview.appendChild(card);
    }
}

function revokePreview(item) {
    if (item.previewURL) {
        URL.revokeObjectURL(item.previewURL);
        item.previewURL = '';
    }
}

export function showAttachmentStatus(text, kind = 'error') {
    setAttachmentStatus(text, kind);
}

function setAttachmentStatus(text, kind) {
    if (!elements.status) {
        return;
    }

    elements.status.textContent = text;
    elements.status.className = `attachment-status${kind ? ' ' + kind : ''}`;
}

export function renderMessageAttachments(container, attachments) {
    if (!container) {
        return;
    }

    const items = (Array.isArray(attachments) ? attachments : [])
        .filter(attachment => attachment && attachment.id);

    if (items.length === 0) {
        container.hidden = true;
        container.replaceChildren();
        return;
    }

    const images = items.filter(isImageAttachment);
    const documents = items.filter(attachment => !isImageAttachment(attachment));

    container.hidden = false;
    container.className = 'message-attachments';
    if (documents.length > 0) {
        container.classList.add('has-documents');
    }
    container.replaceChildren();

    if (images.length > 0) {
        const grid = document.createElement('div');
        grid.className = `message-image-grid attachments-${Math.min(images.length, 4)}`;

        images.forEach((attachment, index) => {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'message-attachment';
            button.setAttribute('aria-label', `Открыть фото ${index + 1} из ${images.length}`);
            button.dataset.mediaId = String(attachment.id);

            const image = document.createElement('img');
            image.alt = 'Фото';
            image.loading = 'lazy';
            image.decoding = 'async';
            image.dataset.mediaID = String(attachment.id);
            image.dataset.variant = 'thumb';
            button.appendChild(image);

            button.addEventListener('click', () => {
                if (state.selectionMode) {
                    return;
                }
                openLightbox(images, index);
            });

            grid.appendChild(button);
            observeImage(button, image, String(attachment.id));
        });

        container.appendChild(grid);
    }

    if (documents.length > 0) {
        const list = document.createElement('div');
        list.className = 'message-documents';

        for (const attachment of documents) {
            list.appendChild(createDocumentItem(attachment));
        }

        container.appendChild(list);
    }
}

function isImageAttachment(attachment) {
    if (attachment.kind === 'image') {
        return true;
    }
    if (attachment.kind === 'document') {
        return false;
    }

    return typeof attachment.content_type === 'string'
        && attachment.content_type.startsWith('image/');
}

function createDocumentItem(attachment) {
    const fileName = attachmentFileName(attachment);
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'message-document';
    button.setAttribute('aria-label', `Скачать файл ${fileName}`);
    button.title = `Скачать ${fileName}`;

    const badge = document.createElement('span');
    badge.className = 'message-document-ext';
    badge.textContent = fileExtension(fileName);

    const meta = document.createElement('span');
    meta.className = 'message-document-meta';

    const name = document.createElement('span');
    name.className = 'message-document-name';
    name.textContent = fileName;

    const details = document.createElement('span');
    details.className = 'message-document-details';
    details.textContent = formatFileSize(attachment.size);

    meta.append(name, details);

    const icon = document.createElement('span');
    icon.className = 'message-document-download';
    icon.setAttribute('aria-hidden', 'true');
    icon.innerHTML = '<svg viewBox="0 0 24 24"><path d="M12 3v12m0 0l-4-4m4 4l4-4M4 21h16" /></svg>';

    button.append(badge, meta, icon);
    button.addEventListener('click', async () => {
        if (state.selectionMode || button.classList.contains('downloading')) {
            return;
        }

        button.classList.add('downloading');
        button.setAttribute('aria-busy', 'true');
        try {
            await downloadAttachment(attachment);
        } catch (error) {
            console.warn('download chat file failed', error);
            showAttachmentStatus('Не удалось скачать файл.', 'error');
        } finally {
            button.classList.remove('downloading');
            button.removeAttribute('aria-busy');
        }
    });

    return button;
}

async function downloadAttachment(attachment) {
    const response = await window.auth.apiFetch(
        `/api/chat/media/${encodeURIComponent(attachment.id)}`
    );
    if (!response.ok) {
        throw new Error(await readErrorMessage(response));
    }

    const blob = await response.blob();
    const fileName = attachmentFileName(attachment);
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = fileName;
    link.style.display = 'none';
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function attachmentFileName(attachment) {
    if (attachment.file_name) {
        return attachment.file_name;
    }

    switch (attachment.content_type) {
    case 'image/jpeg':
        return 'photo.jpg';
    case 'image/png':
        return 'photo.png';
    case 'image/webp':
        return 'photo.webp';
    default:
        return 'file';
    }
}

function fileExtension(fileName) {
    const base = String(fileName || '').split(/[\\/]/).pop();
    const dot = base.lastIndexOf('.');
    const ext = dot > 0 ? base.slice(dot + 1) : '';

    return ext && ext.length <= 8 ? ext.toUpperCase() : 'FILE';
}

function formatFileSize(bytes) {
    const size = Number(bytes);
    if (!Number.isFinite(size) || size <= 0) {
        return '';
    }
    if (size < 1024) {
        return `${Math.round(size)} Б`;
    }

    const units = ['КБ', 'МБ', 'ГБ'];
    let value = size;
    let unit = -1;
    while (value >= 1024 && unit < units.length - 1) {
        value /= 1024;
        unit++;
    }

    const formatted = value >= 10
        ? String(Math.round(value))
        : value.toFixed(1).replace('.', ',');

    return `${formatted} ${units[unit]}`;
}

function observeImage(button, image, mediaID) {
    if (!('IntersectionObserver' in window)) {
        loadThumb(button, image, mediaID);
        return;
    }

    if (!thumbObserver) {
        thumbObserver = new IntersectionObserver(entries => {
            for (const entry of entries) {
                if (!entry.isIntersecting) {
                    continue;
                }

                const target = entry.target;
                thumbObserver.unobserve(target);
                loadThumb(target.closest('.message-attachment'), target, target.dataset.mediaID);
            }
        }, { rootMargin: '200px 0px' });
    }

    thumbObserver.observe(image);
}

async function loadThumb(button, image, mediaID) {
    if (!mediaID || !button) {
        return;
    }

    button.classList.add('loading');
    try {
        image.src = await getBlobURL(mediaID, 'thumb');
        button.classList.add('loaded');
    } catch (error) {
        console.warn('load chat image failed', error);
        button.classList.add('error');
        image.alt = 'Фото недоступно';
    } finally {
        button.classList.remove('loading');
    }
}

async function getBlobURL(mediaID, variant) {
    const key = `${mediaID}:${variant}`;
    if (cache.has(key)) {
        return cache.get(key);
    }

    const response = await window.auth.apiFetch(
        `/api/chat/media/${encodeURIComponent(mediaID)}?variant=${encodeURIComponent(variant)}`
    );
    if (!response.ok) {
        throw new Error(await readErrorMessage(response));
    }

    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    cache.set(key, url);

    return url;
}

export function revokeAttachmentCache() {
    closeLightbox();

    for (const url of cache.values()) {
        URL.revokeObjectURL(url);
    }
    cache = new Map();

    if (thumbObserver) {
        thumbObserver.disconnect();
        thumbObserver = null;
    }
}

function openLightbox(attachments, index) {
    if (!lightbox) {
        lightbox = createLightbox();
    }

    lightboxItems = attachments;
    lightboxIndex = index;
    lightboxPreviousFocus = document.activeElement;
    lightbox.root.hidden = false;
    document.body.classList.add('lightbox-open');

    updateLightbox();
    lightbox.close.focus();
}

function closeLightbox() {
    if (!lightbox || lightbox.root.hidden) {
        return;
    }

    lightbox.root.hidden = true;
    document.body.classList.remove('lightbox-open');

    if (lightboxPreviousFocus && typeof lightboxPreviousFocus.focus === 'function') {
        lightboxPreviousFocus.focus();
    }
    lightboxPreviousFocus = null;
}

function showPreviousLightboxImage() {
    if (lightboxItems.length < 2) {
        return;
    }
    lightboxIndex = (lightboxIndex - 1 + lightboxItems.length) % lightboxItems.length;
    updateLightbox();
}

function showNextLightboxImage() {
    if (lightboxItems.length < 2) {
        return;
    }
    lightboxIndex = (lightboxIndex + 1) % lightboxItems.length;
    updateLightbox();
}

async function updateLightbox() {
    if (!lightbox) {
        return;
    }

    const attachment = lightboxItems[lightboxIndex];
    if (!attachment) {
        closeLightbox();
        return;
    }

    const mediaID = String(attachment.id);
    const many = lightboxItems.length > 1;
    lightbox.previous.hidden = !many;
    lightbox.next.hidden = !many;
    lightbox.counter.textContent = `${lightboxIndex + 1} / ${lightboxItems.length}`;
    lightbox.image.alt = `Фото ${lightboxIndex + 1}`;

    try {
        lightbox.image.src = await getBlobURL(mediaID, 'full');
    } catch (error) {
        console.warn('load full chat image failed', error);
        lightbox.image.removeAttribute('src');
        lightbox.image.alt = 'Фото недоступно';
    }
}

function createLightbox() {
    const root = document.createElement('div');
    root.className = 'photo-lightbox';
    root.hidden = true;
    root.setAttribute('role', 'dialog');
    root.setAttribute('aria-modal', 'true');
    root.setAttribute('aria-label', 'Просмотр фотографии');

    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'photo-lightbox-close';
    close.setAttribute('aria-label', 'Закрыть');
    setLightboxIcon(close, 'M6 6l12 12M18 6L6 18');

    const previous = document.createElement('button');
    previous.type = 'button';
    previous.className = 'photo-lightbox-nav previous';
    previous.setAttribute('aria-label', 'Предыдущее фото');
    setLightboxIcon(previous, 'M15 5l-7 7 7 7');

    const next = document.createElement('button');
    next.type = 'button';
    next.className = 'photo-lightbox-nav next';
    next.setAttribute('aria-label', 'Следующее фото');
    setLightboxIcon(next, 'M9 5l7 7-7 7');

    const image = document.createElement('img');
    image.className = 'photo-lightbox-image';
    image.alt = '';

    const counter = document.createElement('div');
    counter.className = 'photo-lightbox-counter';
    counter.setAttribute('aria-live', 'polite');

    root.append(close, previous, image, next, counter);
    document.body.appendChild(root);

    close.addEventListener('click', closeLightbox);
    previous.addEventListener('click', showPreviousLightboxImage);
    next.addEventListener('click', showNextLightboxImage);
    root.addEventListener('click', event => {
        if (event.target === root) {
            closeLightbox();
        }
    });

    document.addEventListener('keydown', event => {
        if (root.hidden) {
            return;
        }
        if (event.key === 'Escape') {
            event.preventDefault();
            closeLightbox();
        } else if (event.key === 'ArrowLeft') {
            event.preventDefault();
            showPreviousLightboxImage();
        } else if (event.key === 'ArrowRight') {
            event.preventDefault();
            showNextLightboxImage();
        }
    });

    return { root, close, previous, next, image, counter };
}

function setLightboxIcon(button, path) {
    button.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${path}" /></svg>`;
}

async function readErrorMessage(response) {
    let text = '';
    try {
        text = (await response.text()).trim();
    } catch (error) {
        console.warn('read media error body failed', error);
    }

    if (!text) {
        return `Ошибка ${response.status}`;
    }

    try {
        const data = JSON.parse(text);
        const message = typeof data.message === 'string' ? data.message : text;
        return SERVER_MESSAGES[message] || message;
    } catch (error) {
        return SERVER_MESSAGES[text] || text;
    }
}
