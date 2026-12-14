import { deletePost, describeError, setPostLike } from './api.js';
import { createAvatar } from './avatars.js';
import { createCommentsController } from './comments.js';
import {
    displayName,
    formatCount,
    formatDateTime,
    formatRelativeTime,
    loginHandle,
    userPageURL
} from './format.js';
import { showToast } from './ui.js';

const postTemplate = document.getElementById('post-template');

export function createPostCard(post, { currentUser, onDeleted }) {
    const node = postTemplate.content.firstElementChild.cloneNode(true);
    node.dataset.postId = post.id;

    const authorURL = userPageURL(post.author_id);
    const avatarLink = document.createElement('a');
    avatarLink.href = authorURL;
    avatarLink.className = 'post-avatar-link';
    avatarLink.setAttribute('aria-label', `Посты пользователя ${displayName(post)}`);
    avatarLink.appendChild(createAvatar(post.author_id, displayName(post), 'post-avatar'));
    node.querySelector('.post-avatar-slot').replaceWith(avatarLink);

    const authorName = node.querySelector('.post-author-name');
    authorName.textContent = displayName(post);
    authorName.href = authorURL;

    const authorLogin = node.querySelector('.post-author-login');
    authorLogin.textContent = loginHandle(post.author_login);
    authorLogin.href = authorURL;

    const time = node.querySelector('.post-time');
    time.dateTime = post.created_at || '';
    time.title = formatDateTime(post.created_at);
    time.dataset.isoTime = post.created_at || '';
    time.textContent = formatRelativeTime(post.created_at);

    node.querySelector('.post-text').textContent = post.text;
    renderPostPhotos(node, post);

    const likeButton = node.querySelector('.like-action');
    const likeCount = node.querySelector('.like-count');
    const commentsButton = node.querySelector('.comments-action');
    const commentsCount = node.querySelector('.comments-count');
    const commentsSection = node.querySelector('.comments-section');
    const deleteButton = node.querySelector('.post-delete');

    let likeBusy = false;

    renderLike();
    likeButton.addEventListener('click', toggleLikeAsync);

    const commentsController = createCommentsController({
        post,
        section: commentsSection,
        elements: {
            list: commentsSection.querySelector('.comments-list'),
            more: commentsSection.querySelector('.comments-more'),
            form: commentsSection.querySelector('.comment-form'),
            formAvatar: commentsSection.querySelector('.comment-form-avatar-slot'),
            input: commentsSection.querySelector('.comment-input'),
            submit: commentsSection.querySelector('.comment-submit'),
            replyBanner: commentsSection.querySelector('.reply-banner'),
            replyText: commentsSection.querySelector('.reply-banner-text'),
            replyCancel: commentsSection.querySelector('.reply-cancel'),
            status: commentsSection.querySelector('.comment-status')
        },
        currentUser,
        onCountChange: delta => {
            post.comments_count = Math.max(0, (Number(post.comments_count) || 0) + delta);
            renderCommentsCount();
        }
    });

    commentsButton.addEventListener('click', () => {
        if (commentsSection.hidden) {
            commentsSection.hidden = false;
            commentsButton.classList.add('expanded');
            commentsButton.setAttribute('aria-expanded', 'true');
            commentsController.open();
        } else {
            commentsSection.hidden = true;
            commentsButton.classList.remove('expanded');
            commentsButton.setAttribute('aria-expanded', 'false');
            commentsController.close();
        }
    });

    if (currentUser && post.author_id === currentUser.id) {
        deleteButton.hidden = false;
        deleteButton.addEventListener('click', removePost);
    }

    renderCommentsCount();

    return node;

    function renderLike() {
        const liked = Boolean(post.liked_by_me);
        likeButton.classList.toggle('liked', liked);
        likeButton.setAttribute('aria-pressed', String(liked));
        likeButton.setAttribute('aria-label', liked ? 'Убрать отметку «Нравится»' : 'Нравится');
        likeCount.textContent = formatCount(post.likes_count);
    }

    function renderCommentsCount() {
        commentsCount.textContent = formatCount(post.comments_count);
    }

    async function toggleLikeAsync() {
        if (likeBusy) {
            return;
        }

        likeBusy = true;
        likeButton.disabled = true;

        const previousLiked = Boolean(post.liked_by_me);
        const previousCount = Number(post.likes_count) || 0;
        const nextLiked = !previousLiked;

        post.liked_by_me = nextLiked;
        post.likes_count = Math.max(0, previousCount + (nextLiked ? 1 : -1));
        renderLike();

        try {
            const result = await setPostLike(post.id, nextLiked);
            if (result) {
                post.likes_count = Number(result.likes_count) || 0;
                post.liked_by_me = Boolean(result.liked_by_me);
            }
        } catch (error) {
            post.liked_by_me = previousLiked;
            post.likes_count = previousCount;
            showToast(describeError(error), 'error');
        } finally {
            likeBusy = false;
            likeButton.disabled = false;
            renderLike();
        }
    }

    async function removePost() {
        if (!window.confirm('Удалить пост? Это действие нельзя отменить.')) {
            return;
        }

        deleteButton.disabled = true;
        node.classList.add('removing');

        try {
            await deletePost(post.id);
            window.setTimeout(() => {
                node.remove();
                onDeleted(post);
            }, 160);
            showToast('Пост удалён.');
        } catch (error) {
            deleteButton.disabled = false;
            node.classList.remove('removing');
            showToast(describeError(error), 'error');
        }
    }
}

function renderPostPhotos(node, post) {
    const container = node.querySelector('.post-photos');
    if (!container) {
        return;
    }

    const photos = (Array.isArray(post.photos) ? post.photos : [])
        .filter(photo => photo && (photo.thumb_url || photo.url));

    if (photos.length === 0) {
        container.hidden = true;
        return;
    }

    container.hidden = false;
    container.className = `post-photos photos-${Math.min(photos.length, 4)}`;

    const visible = photos.length > 4 ? photos.slice(0, 4) : photos;
    const author = displayName(post);
    const sizes = photos.length === 1
        ? '(max-width: 640px) 100vw, 600px'
        : '(max-width: 640px) 50vw, 300px';

    visible.forEach((photo, index) => {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'post-photo';
        button.setAttribute('aria-label', `Открыть фото ${index + 1} из ${photos.length}`);

        if (photos.length === 1 && photo.width && photo.height) {
            button.style.aspectRatio = `${photo.width} / ${photo.height}`;
        }

        const image = document.createElement('img');
        image.src = photo.thumb_url || photo.url;
        image.alt = photos.length === 1 ? `Фото ${author}` : `Фото ${author}, ${index + 1}`;
        image.loading = 'lazy';
        image.decoding = 'async';
        if (photo.thumb_url && photo.url) {
            image.srcset = `${photo.thumb_url} 640w, ${photo.url} 2048w`;
            image.sizes = sizes;
        }
        if (photo.width) {
            image.width = photo.width;
        }
        if (photo.height) {
            image.height = photo.height;
        }

        button.appendChild(image);

        if (index === 3 && photos.length > 4) {
            const more = document.createElement('span');
            more.className = 'post-photo-more';
            more.textContent = `+${photos.length - 4}`;
            button.appendChild(more);
        }

        button.addEventListener('click', () => {
            openPhotoLightbox(photos, index, author);
        });
        container.appendChild(button);
    });
}

let lightbox = null;
let lightboxPhotos = [];
let lightboxIndex = 0;
let lightboxAuthor = '';
let lightboxPreviousFocus = null;

function openPhotoLightbox(photos, index, author) {
    if (!lightbox) {
        lightbox = createLightbox();
    }

    lightboxPhotos = photos;
    lightboxIndex = index;
    lightboxAuthor = author;
    lightboxPreviousFocus = document.activeElement;

    lightbox.root.hidden = false;
    document.body.classList.add('lightbox-open');
    updateLightbox();
    lightbox.close.focus();
}

function closePhotoLightbox() {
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

function showPreviousPhoto() {
    if (lightboxPhotos.length < 2) {
        return;
    }

    lightboxIndex = (lightboxIndex - 1 + lightboxPhotos.length) % lightboxPhotos.length;
    updateLightbox();
}

function showNextPhoto() {
    if (lightboxPhotos.length < 2) {
        return;
    }

    lightboxIndex = (lightboxIndex + 1) % lightboxPhotos.length;
    updateLightbox();
}

function updateLightbox() {
    if (!lightbox) {
        return;
    }

    const photo = lightboxPhotos[lightboxIndex];
    if (!photo) {
        closePhotoLightbox();
        return;
    }

    lightbox.image.src = photo.url || photo.thumb_url;
    lightbox.image.alt = `Фото ${lightboxAuthor}, ${lightboxIndex + 1}`;
    lightbox.counter.textContent = `${lightboxIndex + 1} / ${lightboxPhotos.length}`;

    const many = lightboxPhotos.length > 1;
    lightbox.previous.hidden = !many;
    lightbox.next.hidden = !many;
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

    close.addEventListener('click', closePhotoLightbox);
    previous.addEventListener('click', showPreviousPhoto);
    next.addEventListener('click', showNextPhoto);

    root.addEventListener('click', event => {
        if (event.target === root) {
            closePhotoLightbox();
        }
    });

    document.addEventListener('keydown', event => {
        if (root.hidden) {
            return;
        }

        if (event.key === 'Escape') {
            event.preventDefault();
            closePhotoLightbox();
        } else if (event.key === 'ArrowLeft') {
            event.preventDefault();
            showPreviousPhoto();
        } else if (event.key === 'ArrowRight') {
            event.preventDefault();
            showNextPhoto();
        }
    });

    return {
        root,
        close,
        previous,
        next,
        image,
        counter
    };
}

function setLightboxIcon(button, path) {
    button.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${path}" /></svg>`;
}

export function openPhotoPreview(url, label = 'Фото') {
    if (!url) {
        return;
    }

    openPhotoLightbox([{ url, thumb_url: url }], 0, label);
}

export function refreshRelativeTimes(root = document) {
    root.querySelectorAll('[data-iso-time]').forEach(element => {
        element.textContent = formatRelativeTime(element.dataset.isoTime);
    });
}
