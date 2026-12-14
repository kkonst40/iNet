import {
    createPost,
    deletePostPhoto,
    describeError,
    getFeed,
    getMyProfile,
    getPost,
    uploadPostPhoto
} from './api.js';
import { createAvatar, primeAvatar } from './avatars.js';
import { displayName } from './format.js';
import { createPostCard, refreshRelativeTimes } from './posts.js';
import { autoGrow, setStatus, showToast } from './ui.js';

const PAGE_SIZE = 10;
const MAX_POST_LENGTH = 5000;
const MAX_POST_PHOTOS = 10;
const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
const ALLOWED_PHOTO_TYPES = new Set(['image/jpeg', 'image/jpg', 'image/png', 'image/webp']);

const elements = {
    postForm: document.getElementById('post-form'),
    postText: document.getElementById('post-text'),
    postCounter: document.getElementById('post-counter'),
    postSubmit: document.getElementById('post-submit'),
    postStatus: document.getElementById('post-status'),
    postPhotoButton: document.getElementById('post-photo-button'),
    postPhotoInput: document.getElementById('post-photo-input'),
    postPhotos: document.getElementById('post-photos'),
    feedList: document.getElementById('feed-list'),
    feedStatus: document.getElementById('feed-status'),
    feedEmpty: document.getElementById('feed-empty'),
    feedLoading: document.getElementById('feed-loading'),
    feedEnd: document.getElementById('feed-end'),
    loadMore: document.getElementById('load-more'),
    sentinel: document.getElementById('feed-sentinel')
};

const state = {
    currentUser: null,
    nextCursor: null,
    loading: false,
    exhausted: false,
    autoLoadPaused: false,
    initialError: '',
    count: 0,
    composerBusy: false,
    photos: []
};

let composerStatusTimer = null;
let photoSeq = 0;

init();

async function init() {
    bindEvents();
    setupInfiniteScroll();

    await loadCurrentUser();
    await loadFeed({ reset: true });

    window.setInterval(() => refreshRelativeTimes(), 60_000);
    document.addEventListener('visibilitychange', () => {
        if (!document.hidden) {
            refreshRelativeTimes();
        }
    });
}

function bindEvents() {
    elements.postText.addEventListener('input', updateComposer);
    elements.postText.addEventListener('keydown', event => {
        if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
            event.preventDefault();
            elements.postForm.requestSubmit();
        }
    });
    elements.postText.addEventListener('paste', event => {
        const files = Array.from(event.clipboardData?.files || []);
        if (files.length === 0) {
            return;
        }

        event.preventDefault();
        addPhotos(files);
    });
    elements.postForm.addEventListener('submit', onPostSubmit);
    elements.postForm.addEventListener('dragover', event => {
        if (!event.dataTransfer?.types.includes('Files')) {
            return;
        }

        event.preventDefault();
        elements.postForm.classList.add('drag-over');
    });
    elements.postForm.addEventListener('dragleave', event => {
        if (!elements.postForm.contains(event.relatedTarget)) {
            elements.postForm.classList.remove('drag-over');
        }
    });
    elements.postForm.addEventListener('drop', event => {
        if (!event.dataTransfer?.files?.length) {
            return;
        }

        event.preventDefault();
        elements.postForm.classList.remove('drag-over');
        addPhotos(event.dataTransfer.files);
    });

    if (elements.postPhotoButton && elements.postPhotoInput) {
        elements.postPhotoButton.addEventListener('click', () => {
            elements.postPhotoInput.click();
        });
        elements.postPhotoInput.addEventListener('change', () => {
            addPhotos(elements.postPhotoInput.files);
            elements.postPhotoInput.value = '';
        });
    }

    elements.loadMore.addEventListener('click', () => {
        state.autoLoadPaused = false;
        loadFeed();
    });

    updateComposer();
}

function setupInfiniteScroll() {
    if (!('IntersectionObserver' in window)) {
        return;
    }

    const observer = new IntersectionObserver(entries => {
        if (entries.some(entry => entry.isIntersecting)) {
            maybeAutoLoad();
        }
    }, { rootMargin: '600px 0px' });

    observer.observe(elements.sentinel);
}

async function loadCurrentUser() {
    try {
        state.currentUser = await getMyProfile();
    } catch (error) {
        console.warn('load current profile failed', error);
        const userID = window.auth.getUserID();
        if (userID) {
            state.currentUser = {
                id: userID,
                login: window.auth.getUserName() || '',
                nickname: ''
            };
        }
    }

    if (!state.currentUser) {
        return;
    }

    primeAvatar(state.currentUser.id, state.currentUser.avatar_url);
    renderCurrentUser(state.currentUser);
}

function renderCurrentUser(user) {
    replaceWithAvatar('composer-avatar', user, 'composer-avatar');
}

function replaceWithAvatar(elementID, user, className) {
    const slot = document.getElementById(elementID);
    if (!slot) {
        return;
    }

    slot.replaceWith(createAvatar(user.id, displayName(user), className));
}

async function loadFeed({ reset = false } = {}) {
    if (state.loading) {
        return;
    }
    if (!reset && (state.exhausted || state.autoLoadPaused)) {
        return;
    }

    state.loading = true;

    if (reset) {
        state.nextCursor = null;
        state.exhausted = false;
        state.autoLoadPaused = false;
        state.initialError = '';
        state.count = 0;
        elements.feedList.replaceChildren();
        hideFeedStatus();
    }

    updateFeedChrome();

    try {
        const data = await getFeed({
            from: reset ? null : state.nextCursor,
            count: PAGE_SIZE
        });
        const posts = data && Array.isArray(data.posts) ? data.posts : [];

        posts.forEach(post => renderPost(post));

        state.nextCursor = (data && data.next_cursor) || null;
        state.exhausted = !state.nextCursor;
        state.initialError = '';
        hideFeedStatus();
    } catch (error) {
        const message = describeError(error);

        if (reset) {
            state.initialError = message;
            showFeedStatus(message, {
                error: true,
                retry: () => loadFeed({ reset: true })
            });
        } else {
            state.autoLoadPaused = true;
            showFeedStatus(message, {
                error: true,
                retry: () => {
                    state.autoLoadPaused = false;
                    loadFeed();
                }
            });
        }

        showToast(message, 'error');
    } finally {
        state.loading = false;
        updateFeedChrome();
        window.requestAnimationFrame(maybeAutoLoad);
    }
}

function maybeAutoLoad() {
    if (state.loading || state.exhausted || state.autoLoadPaused) {
        return;
    }

    const rect = elements.sentinel.getBoundingClientRect();
    if (rect.top <= window.innerHeight + 600) {
        loadFeed();
    }
}

function renderPost(post, { prepend = false } = {}) {
    // Пост мог быть добавлен локально после публикации и одновременно
    // прийти в ответе /feed. Не показываем его дважды.
    if (elements.feedList.querySelector(`[data-post-id="${post.id}"]`)) {
        return null;
    }

    const card = createPostCard(post, {
        currentUser: state.currentUser,
        onDeleted: handlePostDeleted
    });

    if (prepend) {
        elements.feedList.prepend(card);
    } else {
        elements.feedList.appendChild(card);
    }

    state.count++;
    updateFeedChrome();
    return card;
}

function handlePostDeleted() {
    state.count = Math.max(0, state.count - 1);
    updateFeedChrome();

    if (state.count === 0 && !state.exhausted) {
        state.autoLoadPaused = false;
        loadFeed();
    }
}

function updateFeedChrome() {
    const showEmpty = state.exhausted
        && state.count === 0
        && !state.loading
        && !state.initialError;

    elements.feedEmpty.hidden = !showEmpty;
    elements.feedLoading.hidden = !state.loading;

    elements.feedEnd.hidden = state.loading || !state.exhausted || state.count === 0;

    const showMore = !state.loading && !state.exhausted;
    elements.loadMore.hidden = !showMore;
    elements.loadMore.disabled = state.loading;
    elements.loadMore.textContent = state.autoLoadPaused ? 'Повторить' : 'Показать ещё';
}

function showFeedStatus(message, { error = false, retry = null } = {}) {
    elements.feedStatus.hidden = false;
    elements.feedStatus.className = `feed-status${error ? ' error' : ''}`;
    elements.feedStatus.replaceChildren(document.createTextNode(message));

    if (retry) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'secondary-btn';
        button.textContent = 'Повторить';
        button.addEventListener('click', () => {
            hideFeedStatus();
            retry();
        });
        elements.feedStatus.appendChild(button);
    }
}

function hideFeedStatus() {
    elements.feedStatus.hidden = true;
    elements.feedStatus.className = 'feed-status';
    elements.feedStatus.replaceChildren();
}

function updateComposer() {
    const length = Array.from(elements.postText.value).length;
    const text = elements.postText.value.trim();
    const uploading = state.photos.some(photo => photo.status === 'uploading');
    const failed = state.photos.some(photo => photo.status === 'error');
    const ready = readyPhotos();

    elements.postCounter.textContent = `${length} / ${MAX_POST_LENGTH}`;
    elements.postCounter.classList.toggle('limit', length > MAX_POST_LENGTH - 200);

    elements.postSubmit.disabled = state.composerBusy
        || uploading
        || failed
        || (text.length === 0 && ready.length === 0)
        || length > MAX_POST_LENGTH;

    autoGrow(elements.postText, 240);
}

function readyPhotos() {
    return state.photos.filter(photo => photo.status === 'ready' && photo.id);
}

function addPhotos(fileList) {
    const files = Array.from(fileList || []);
    if (files.length === 0) {
        return;
    }

    const freeSlots = MAX_POST_PHOTOS - state.photos.length;
    if (freeSlots <= 0) {
        setComposerStatus(`Можно прикрепить не более ${MAX_POST_PHOTOS} фото.`, 'error');
        return;
    }

    let accepted = 0;
    for (const file of files) {
        if (accepted >= freeSlots) {
            setComposerStatus(`Можно прикрепить не более ${MAX_POST_PHOTOS} фото.`, 'error');
            break;
        }
        if (!ALLOWED_PHOTO_TYPES.has(file.type)) {
            setComposerStatus('Поддерживаются JPEG, PNG и WebP.', 'error');
            continue;
        }
        if (file.size > MAX_PHOTO_BYTES) {
            setComposerStatus('Фото слишком большое. Максимум 10 МБ.', 'error');
            continue;
        }

        const item = {
            key: ++photoSeq,
            file,
            previewURL: URL.createObjectURL(file),
            status: 'uploading',
            removed: false
        };
        state.photos.push(item);
        accepted++;
        void uploadPhoto(item);
    }

    if (accepted > 0) {
        setComposerStatus('', '');
    }
    renderComposerPhotos();
    updateComposer();
}

async function uploadPhoto(item) {
    try {
        const asset = await uploadPostPhoto(item.file);
        if (item.removed) {
            if (asset?.id) {
                deletePostPhoto(asset.id).catch(error => {
                    console.warn('delete removed photo failed', error);
                });
            }
            return;
        }

        item.id = asset.id;
        item.url = asset.url;
        item.thumb_url = asset.thumb_url;
        item.width = asset.width;
        item.height = asset.height;
        item.status = 'ready';
    } catch (error) {
        if (item.removed) {
            return;
        }

        item.status = 'error';
        item.error = describeError(error);
        setComposerStatus(item.error, 'error');
    } finally {
        renderComposerPhotos();
        updateComposer();
    }
}

function removePhoto(item) {
    item.removed = true;

    if (item.previewURL) {
        URL.revokeObjectURL(item.previewURL);
    }
    if (item.id) {
        deletePostPhoto(item.id).catch(error => {
            console.warn('delete post photo failed', error);
        });
    }

    state.photos = state.photos.filter(photo => photo !== item);
    if (!state.photos.some(photo => photo.status === 'error')) {
        setComposerStatus('', '');
    }
    renderComposerPhotos();
    updateComposer();
}

function clearComposerPhotos() {
    for (const item of state.photos) {
        item.removed = true;
        if (item.previewURL) {
            URL.revokeObjectURL(item.previewURL);
        }
    }
    state.photos = [];
    renderComposerPhotos();
}

function renderComposerPhotos() {
    if (!elements.postPhotos) {
        return;
    }

    elements.postPhotos.replaceChildren();
    elements.postPhotos.hidden = state.photos.length === 0;

    for (const item of state.photos) {
        const card = document.createElement('div');
        card.className = `composer-photo ${item.status}`;

        const image = document.createElement('img');
        image.src = item.previewURL;
        image.alt = '';
        card.appendChild(image);

        const remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'composer-photo-remove';
        remove.setAttribute('aria-label', 'Удалить фото');
        remove.textContent = '×';
        remove.addEventListener('click', () => removePhoto(item));
        card.appendChild(remove);

        if (item.status === 'uploading') {
            const status = document.createElement('span');
            status.className = 'composer-photo-status';
            status.textContent = 'Загрузка…';
            card.appendChild(status);
        } else if (item.status === 'error') {
            card.title = item.error || 'Не удалось загрузить фото.';
            const status = document.createElement('span');
            status.className = 'composer-photo-status error';
            status.textContent = 'Ошибка';
            card.appendChild(status);
        }

        elements.postPhotos.appendChild(card);
    }
}

async function onPostSubmit(event) {
    event.preventDefault();

    if (state.composerBusy) {
        return;
    }

    const text = elements.postText.value.trim();
    const photos = readyPhotos();

    if (state.photos.some(photo => photo.status === 'uploading')) {
        setComposerStatus('Дождитесь загрузки фотографий.', '');
        return;
    }
    if (state.photos.some(photo => photo.status === 'error')) {
        setComposerStatus('Удалите фото с ошибкой, чтобы продолжить.', 'error');
        return;
    }
    if (!text && photos.length === 0) {
        return;
    }

    state.composerBusy = true;
    updateComposer();
    setComposerStatus('Публикуем…', '');

    try {
        const postID = await createPost(text, photos.map(photo => photo.id));
        let post = null;

        try {
            post = await getPost(postID);
        } catch (error) {
            console.warn('load created post failed', error);
        }

        if (!post && state.currentUser) {
            post = {
                id: postID,
                author_id: state.currentUser.id,
                author_login: state.currentUser.login || '',
                author_nickname: displayName(state.currentUser),
                text,
                created_at: new Date().toISOString(),
                likes_count: 0,
                comments_count: 0,
                liked_by_me: false,
                photos: photos.map((photo, position) => ({
                    id: photo.id,
                    url: photo.url,
                    thumb_url: photo.thumb_url,
                    width: photo.width,
                    height: photo.height,
                    position
                }))
            };
        }

        if (post) {
            if (state.initialError) {
                state.initialError = '';
                hideFeedStatus();
            }

            const card = renderPost(post, { prepend: true });
            if (card) {
                card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }
            window.requestAnimationFrame(maybeAutoLoad);
        }

        elements.postText.value = '';
        clearComposerPhotos();
        updateComposer();
        setComposerStatus('Пост опубликован.', 'success');
    } catch (error) {
        setComposerStatus(describeError(error), 'error');
    } finally {
        state.composerBusy = false;
        updateComposer();
    }
}

function setComposerStatus(text, kind) {
    setStatus(elements.postStatus, text, kind);

    if (composerStatusTimer) {
        window.clearTimeout(composerStatusTimer);
        composerStatusTimer = null;
    }

    if (kind === 'success') {
        composerStatusTimer = window.setTimeout(() => {
            setStatus(elements.postStatus, '', '');
            composerStatusTimer = null;
        }, 3000);
    }
}
