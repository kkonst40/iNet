// HTTP-клиент страницы ленты. Авторизацию, refresh access-токена и
// редирект на логин берёт на себя глобальный auth из /assets/js/auth.js.

const SERVER_MESSAGES = {
    'Post not found': 'Пост не найден.',
    'Comment not found': 'Комментарий не найден.',
    'User not found': 'Пользователь не найден.',
    'Access denied': 'Недостаточно прав для этого действия.',
    'Internal server error': 'Внутренняя ошибка сервера.',
    'External service unavailable': 'Сервис временно недоступен.',
    'The request took too long to process': 'Сервер не успел обработать запрос.',
    'Too many requests': 'Слишком много запросов. Попробуйте позже.',
    'request validation failed': 'Проверьте введённые данные.',
    'Conflict': 'Действие уже выполнено.',
    'Media not found': 'Файл не найден.',
    'File too large': 'Файл больше 10 МБ.',
    'Photo too large': 'Фото слишком большое. Максимум 10 МБ.',
    'Unsupported file type': 'Этот формат файла не поддерживается.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG и WebP.',
    'Invalid image': 'Не удалось прочитать изображение.',
    'Image dimensions exceed limits': 'Изображение слишком большое по размерам.',
    'Storage unavailable': 'Хранилище временно недоступно.',
    'Invalid request': 'Некорректный запрос.'
};

export class ApiError extends Error {
    constructor(message, status) {
        super(message);
        this.name = 'ApiError';
        this.status = status;
    }
}

export function describeError(error) {
    if (error instanceof ApiError) {
        return error.message;
    }

    if (error instanceof TypeError) {
        return 'Нет соединения с сервером.';
    }

    return (error && error.message) || 'Что-то пошло не так.';
}

async function readErrorMessage(response) {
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

    try {
        const data = JSON.parse(text);
        const message = typeof data.message === 'string' ? data.message : text;
        return SERVER_MESSAGES[message] || message;
    } catch (error) {
        return SERVER_MESSAGES[text] || text;
    }
}

async function request(url, { method = 'GET', body, rawResponse = false } = {}) {
    const options = { method };
    if (body !== undefined) {
        options.headers = { 'Content-Type': 'application/json' };
        options.body = JSON.stringify(body);
    }

    const response = await window.auth.apiFetch(url, options);

    if (!response.ok) {
        throw new ApiError(await readErrorMessage(response), response.status);
    }

    if (rawResponse) {
        return response;
    }

    if (response.status === 204) {
        return null;
    }

    try {
        return await response.json();
    } catch (error) {
        return null;
    }
}

function feedRequest(path, options) {
    return request(`/api/feed${path}`, options);
}

function profileRequest(path, options) {
    return request(`/api/profile${path}`, options);
}

function pageQuery({ from, count }) {
    const params = new URLSearchParams();
    if (from) {
        params.set('from', from);
    }
    if (count) {
        params.set('count', String(count));
    }

    const query = params.toString();
    return query ? `?${query}` : '';
}

export function getFeed({ from = null, count } = {}) {
    return feedRequest(`/feed${pageQuery({ from, count })}`);
}

export function getPost(postID) {
    return feedRequest(`/posts/${encodeURIComponent(postID)}`);
}

export function getUserProfile(userID) {
    return feedRequest(`/users/${encodeURIComponent(userID)}`);
}

export function getUserProfileByLogin(login) {
    return feedRequest(`/users/by-login?login=${encodeURIComponent(login)}`);
}

export function getUserPosts(userID, { from = null, count } = {}) {
    return feedRequest(
        `/users/${encodeURIComponent(userID)}/posts${pageQuery({ from, count })}`
    );
}

export function getFollowers(userID, { from = null, count } = {}) {
    return feedRequest(
        `/users/${encodeURIComponent(userID)}/followers${pageQuery({ from, count })}`
    );
}

export function getFollowing(userID, { from = null, count } = {}) {
    return feedRequest(
        `/users/${encodeURIComponent(userID)}/following${pageQuery({ from, count })}`
    );
}

export function followUser(userID) {
    return feedRequest(`/users/${encodeURIComponent(userID)}/subscription`, {
        method: 'PUT'
    });
}

export function unfollowUser(userID) {
    return feedRequest(`/users/${encodeURIComponent(userID)}/subscription`, {
        method: 'DELETE'
    });
}

export async function createPost(text, photoIDs = []) {
    const response = await feedRequest('/posts', {
        method: 'POST',
        body: { text, photo_ids: photoIDs },
        rawResponse: true
    });

    return locationID(response, '/posts/');
}

export async function uploadPostPhoto(file) {
    const formData = new FormData();
    formData.append('photo', file);

    const response = await window.auth.apiFetch('/api/media/uploads?purpose=post', {
        method: 'POST',
        body: formData
    });

    if (!response.ok) {
        throw new ApiError(await readErrorMessage(response), response.status);
    }

    return response.json();
}

export async function deletePostPhoto(mediaID) {
    const response = await window.auth.apiFetch(
        `/api/media/uploads/${encodeURIComponent(mediaID)}`,
        { method: 'DELETE' }
    );

    if (response.ok || response.status === 404) {
        return;
    }

    throw new ApiError(await readErrorMessage(response), response.status);
}

export function deletePost(postID) {
    return feedRequest(`/posts/${encodeURIComponent(postID)}`, { method: 'DELETE' });
}

export function setPostLike(postID, liked) {
    return feedRequest(`/posts/${encodeURIComponent(postID)}/likes`, {
        method: liked ? 'POST' : 'DELETE'
    });
}

export function getComments(postID, { from = null, count } = {}) {
    return feedRequest(
        `/posts/${encodeURIComponent(postID)}/comments${pageQuery({ from, count })}`
    );
}

export async function createComment(postID, text, parentCommentID = null) {
    const body = { text };
    if (parentCommentID) {
        body.parent_comment_id = parentCommentID;
    }

    const response = await feedRequest(`/posts/${encodeURIComponent(postID)}/comments`, {
        method: 'POST',
        body,
        rawResponse: true
    });

    return locationID(response, '/comments/');
}

export function deleteComment(commentID) {
    return feedRequest(`/comments/${encodeURIComponent(commentID)}`, { method: 'DELETE' });
}

export function getMyProfile() {
    return profileRequest('/me');
}

export function getUserProfileDetails(userID) {
    return profileRequest(`/profiles/${encodeURIComponent(userID)}`);
}

export function getAvatars(userIDs) {
    const ids = userIDs.map(encodeURIComponent).join(',');
    return profileRequest(`/avatars?ids=${ids}`);
}

function locationID(response, prefix) {
    const location = response.headers.get('Location') || '';
    const parts = location.split('/').filter(Boolean);
    const id = parts.length > 0 ? parts[parts.length - 1] : '';

    if (!id || !location.includes(prefix)) {
        throw new ApiError('Сервер не вернул идентификатор созданного объекта.', 500);
    }

    return id;
}
