import { createComment, deleteComment, describeError, getComments } from './api.js';
import { createAvatar } from './avatars.js';
import {
    displayName,
    formatDateTime,
    formatRelativeTime,
    loginHandle,
    plural,
    userPageURL
} from './format.js';
import { autoGrow, setStatus } from './ui.js';

const PAGE_SIZE = 20;
const MAX_INDENT_DEPTH = 3;
const commentTemplate = document.getElementById('comment-template');

export function createCommentsController({ post, section, elements, currentUser, onCountChange }) {
    const state = {
        loaded: false,
        loading: false,
        submitting: false,
        deleting: new Set(),
        roots: [],
        nextCursor: null,
        loadError: '',
        moreError: '',
        replyTo: null
    };

    const currentUserID = currentUser ? currentUser.id : null;

    elements.formAvatar.appendChild(
        createAvatar(currentUserID, displayName(currentUser), 'comment-form-avatar')
    );

    elements.form.addEventListener('submit', event => {
        event.preventDefault();
        submit();
    });

    elements.input.addEventListener('input', () => autoGrow(elements.input, 160));
    elements.input.addEventListener('keydown', event => {
        if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
            event.preventDefault();
            elements.form.requestSubmit();
        }
    });

    elements.more.addEventListener('click', loadMore);
    elements.replyCancel.addEventListener('click', clearReply);
    elements.list.addEventListener('click', onListClick);

    return { open, close };

    async function open() {
        section.hidden = false;
        if (!state.loaded && !state.loading) {
            await loadFirstPage();
        }
    }

    function close() {
        section.hidden = true;
        clearReply();
    }

    async function loadFirstPage() {
        if (state.loading) {
            return;
        }

        state.loading = true;
        state.loadError = '';
        render();

        try {
            const data = await getComments(post.id, { count: PAGE_SIZE });
            state.roots = normalizeComments(data && data.comments);
            state.nextCursor = (data && data.next_cursor) || null;
            state.loaded = true;
            setStatus(elements.status, '', '');
        } catch (error) {
            state.loadError = describeError(error);
            state.roots = [];
            state.nextCursor = null;
        } finally {
            state.loading = false;
            render();
        }
    }

    async function loadMore() {
        if (state.loading || !state.nextCursor) {
            return;
        }

        state.loading = true;
        state.moreError = '';
        render();

        try {
            const data = await getComments(post.id, {
                from: state.nextCursor,
                count: PAGE_SIZE
            });

            const comments = normalizeComments(data && data.comments);
            state.roots.push(...comments);
            state.nextCursor = (data && data.next_cursor) || null;
            setStatus(elements.status, '', '');
        } catch (error) {
            state.moreError = describeError(error);
            setStatus(elements.status, state.moreError, 'error');
        } finally {
            state.loading = false;
            render();
        }
    }

    async function submit() {
        if (state.submitting) {
            return;
        }

        const text = elements.input.value.trim();
        if (!text) {
            elements.input.focus();
            setStatus(elements.status, 'Введите текст комментария.', 'error');
            return;
        }

        state.submitting = true;
        elements.submit.disabled = true;
        setStatus(elements.status, 'Отправляем…', '');

        try {
            const parentID = state.replyTo ? state.replyTo.id : null;
            const commentID = await createComment(post.id, text, parentID);

            const created = {
                id: commentID,
                post_id: post.id,
                author_id: currentUserID,
                author_login: currentUser ? currentUser.login : '',
                author_nickname: currentUser ? displayName(currentUser) : '',
                parent_comment_id: parentID,
                text,
                created_at: new Date().toISOString(),
                replies: []
            };

            if (parentID) {
                const parent = findComment(state.roots, parentID);
                if (parent) {
                    parent.replies.push(created);
                } else {
                    state.roots.unshift(created);
                }
            } else {
                state.roots.unshift(created);
            }

            state.loadError = '';
            elements.input.value = '';
            autoGrow(elements.input, 160);
            clearReply();
            render();
            onCountChange(1);
            setStatus(elements.status, 'Комментарий добавлен.', 'success');

            window.requestAnimationFrame(() => {
                const node = elements.list.querySelector(
                    `[data-comment-id="${created.id}"]`
                );
                if (node) {
                    node.scrollIntoView({ block: 'nearest' });
                }
            });
        } catch (error) {
            setStatus(elements.status, describeError(error), 'error');
        } finally {
            state.submitting = false;
            elements.submit.disabled = false;
        }
    }

    function onListClick(event) {
        const replyButton = event.target.closest('.comment-reply');
        if (replyButton) {
            const node = replyButton.closest('.comment');
            const comment = findComment(state.roots, node && node.dataset.commentId);
            if (comment) {
                setReply(comment);
            }
            return;
        }

        const deleteButton = event.target.closest('.comment-delete');
        if (deleteButton) {
            const node = deleteButton.closest('.comment');
            const comment = findComment(state.roots, node && node.dataset.commentId);
            if (comment) {
                removeComment(comment);
            }
        }
    }

    function setReply(comment) {
        state.replyTo = comment;
        elements.replyBanner.hidden = false;
        elements.replyText.textContent = `Ответ на ${displayName(comment)}`;
        elements.input.focus();
    }

    function clearReply() {
        state.replyTo = null;
        elements.replyBanner.hidden = true;
        elements.replyText.textContent = '';
    }

    async function removeComment(comment) {
        if (state.deleting.has(comment.id)) {
            return;
        }

        const count = countSubtree(comment);
        const message = count > 1
            ? `Удалить комментарий и ${count - 1} ${plural(count - 1, 'ответ', 'ответа', 'ответов')}?`
            : 'Удалить комментарий?';

        if (!window.confirm(message)) {
            return;
        }

        state.deleting.add(comment.id);
        setStatus(elements.status, 'Удаляем…', '');

        try {
            await deleteComment(comment.id);
            removeFromTree(state.roots, comment.id);

            if (state.replyTo && subtreeContains(comment, state.replyTo.id)) {
                clearReply();
            }

            render();
            onCountChange(-count);
            setStatus(elements.status, 'Комментарий удалён.', 'success');
        } catch (error) {
            setStatus(elements.status, describeError(error), 'error');
        } finally {
            state.deleting.delete(comment.id);
        }
    }

    function render() {
        elements.list.replaceChildren();

        if (state.loading && state.roots.length === 0) {
            elements.list.appendChild(textBlock('comments-empty', 'Загрузка комментариев…'));
        } else if (state.loadError) {
            elements.list.appendChild(loadErrorBlock(state.loadError));
        } else if (state.roots.length === 0) {
            elements.list.appendChild(
                textBlock('comments-empty', 'Комментариев пока нет. Будьте первым.')
            );
        } else {
            state.roots.forEach(comment => {
                elements.list.appendChild(renderComment(comment, 0));
            });
        }

        if (state.loading) {
            elements.more.hidden = true;
        } else if (state.moreError) {
            elements.more.hidden = false;
            elements.more.textContent = 'Повторить';
        } else if (state.nextCursor) {
            elements.more.hidden = false;
            elements.more.textContent = 'Показать ещё комментарии';
        } else {
            elements.more.hidden = true;
            elements.more.textContent = 'Показать ещё комментарии';
        }

        if (state.moreError && !state.loading) {
            setStatus(elements.status, state.moreError, 'error');
        }
    }

    function renderComment(comment, depth) {
        const node = commentTemplate.content.firstElementChild.cloneNode(true);
        node.dataset.commentId = comment.id;

        const authorURL = userPageURL(comment.author_id);
        const avatarLink = document.createElement('a');
        avatarLink.href = authorURL;
        avatarLink.className = 'comment-avatar-link';
        avatarLink.setAttribute('aria-label', `Посты пользователя ${displayName(comment)}`);
        avatarLink.appendChild(
            createAvatar(comment.author_id, displayName(comment), 'comment-avatar')
        );
        node.querySelector('.comment-avatar-slot').replaceWith(avatarLink);

        const authorName = node.querySelector('.comment-author');
        authorName.textContent = displayName(comment);
        authorName.href = authorURL;

        const authorLogin = node.querySelector('.comment-login');
        authorLogin.textContent = loginHandle(comment.author_login);
        authorLogin.href = authorURL;

        const time = node.querySelector('.comment-time');
        time.dateTime = comment.created_at || '';
        time.title = formatDateTime(comment.created_at);
        time.dataset.isoTime = comment.created_at || '';
        time.textContent = formatRelativeTime(comment.created_at);

        node.querySelector('.comment-text').textContent = comment.text;

        const deleteButton = node.querySelector('.comment-delete');
        deleteButton.hidden = !currentUserID || comment.author_id !== currentUserID;

        const repliesContainer = node.querySelector('.comment-replies');
        if (depth >= MAX_INDENT_DEPTH) {
            repliesContainer.classList.add('comment-replies-flat');
        }

        comment.replies.forEach(reply => {
            repliesContainer.appendChild(renderComment(reply, depth + 1));
        });

        return node;
    }

    function loadErrorBlock(message) {
        const block = textBlock('comments-empty', `${message} `);
        const retry = document.createElement('button');
        retry.type = 'button';
        retry.className = 'link-btn';
        retry.textContent = 'Повторить';
        retry.addEventListener('click', loadFirstPage);
        block.appendChild(retry);
        return block;
    }
}

function textBlock(className, text) {
    const block = document.createElement('div');
    block.className = className;
    block.textContent = text;
    return block;
}

function normalizeComments(comments) {
    if (!Array.isArray(comments)) {
        return [];
    }

    return comments.map(normalizeComment);
}

function normalizeComment(comment) {
    return {
        ...comment,
        replies: normalizeComments(comment && comment.replies)
    };
}

function findComment(roots, commentID) {
    if (!commentID) {
        return null;
    }

    for (const comment of roots) {
        if (comment.id === commentID) {
            return comment;
        }

        const nested = findComment(comment.replies, commentID);
        if (nested) {
            return nested;
        }
    }

    return null;
}

function removeFromTree(roots, commentID) {
    for (let i = 0; i < roots.length; i++) {
        if (roots[i].id === commentID) {
            roots.splice(i, 1);
            return true;
        }

        if (removeFromTree(roots[i].replies, commentID)) {
            return true;
        }
    }

    return false;
}

function subtreeContains(comment, commentID) {
    if (comment.id === commentID) {
        return true;
    }

    return comment.replies.some(reply => subtreeContains(reply, commentID));
}

function countSubtree(comment) {
    return 1 + comment.replies.reduce((sum, reply) => sum + countSubtree(reply), 0);
}
