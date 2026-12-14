import { apiRequest } from './api.js';
import {
    clearPendingAttachments,
    getReadyAttachmentIDs,
    hasFailedAttachments,
    hasUploadingAttachments,
    renderMessageAttachments,
    setAttachmentEnabled,
    showAttachmentStatus
} from './attachments.js';
import { createSenderAvatar } from './avatars.js';
import { MESSAGE_MAX_CHARS, MESSAGE_PAGE_SIZE, state } from './state.js';

// Рендеринг сообщений, отправка, редактирование и ответы.
// Контекстное меню и режим выделения живут в отдельных модулях.

export function initMessages() {
    document.getElementById('send-btn').addEventListener('click', handleSend);
    document.getElementById('cancel-edit').addEventListener('click', exitEditMode);
    document.getElementById('cancel-reply').addEventListener('click', clearReply);

    const input = document.getElementById('msg-input');
    input.addEventListener('keydown', (event) => {
        if (event.key !== 'Enter' || event.shiftKey || event.isComposing || event.keyCode === 229) {
            return;
        }

        event.preventDefault();
        handleSend();
    });
    input.addEventListener('input', resizeMessageInput);
    resizeMessageInput();

    document.getElementById('messages').addEventListener('scroll', onMessagesScroll);
}

export async function handleSend() {
    if (state.isSending) {
        return;
    }

    const input = document.getElementById('msg-input');
    const text = input.value.trim();
    const attachmentIDs = state.editingMessageId ? [] : getReadyAttachmentIDs();

    if (!state.currentChatId) return;
    if (!state.editingMessageId && !text && attachmentIDs.length === 0) return;

    if (!state.editingMessageId) {
        if (hasUploadingAttachments()) {
            showAttachmentStatus('Дождитесь загрузки файлов.');
            return;
        }
        if (hasFailedAttachments()) {
            showAttachmentStatus('Удалите файлы с ошибкой, чтобы продолжить.');
            return;
        }
    }

    if (state.editingMessageId) {
        if (messageLength(text) > MESSAGE_MAX_CHARS) {
            alert(`При редактировании сообщение не может быть длиннее ${MESSAGE_MAX_CHARS} символов.`);
            return;
        }

        state.isSending = true;
        input.value = '';
        resizeMessageInput();

        try {
            const response = await window.auth.apiFetch(`/api/chat/messages/${state.editingMessageId}`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ text })
            });

            if (!response.ok) {
                input.value = text;
                resizeMessageInput();
                alert('Не удалось сохранить сообщение.');
                return;
            }

            exitEditMode();
        } catch (error) {
            console.warn('edit message failed', error);
            input.value = text;
            resizeMessageInput();
        } finally {
            state.isSending = false;
        }

        return;
    }

    const chatId = state.currentChatId;
    const reply = state.replyToMessage;
    const replyToID = reply ? reply.id : null;
    const chunks = text ? splitMessageText(text) : [''];
    let sent = 0;

    state.isSending = true;
    input.value = '';
    resizeMessageInput();

    try {
        for (let i = 0; i < chunks.length; i++) {
            const body = { text: chunks[i] };
            if (i === 0) {
                if (replyToID) {
                    body.reply_to_message_id = replyToID;
                }
                if (attachmentIDs.length > 0) {
                    body.attachment_ids = attachmentIDs;
                }
            }

            const response = await window.auth.apiFetch(`/api/chat/chats/${chatId}/messages`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body)
            });

            if (!response.ok) {
                if (state.currentChatId === chatId) {
                    input.value = chunks.slice(i).join('');
                    resizeMessageInput();
                }
                return;
            }

            sent++;

            // Ответ и вложения прикрепляются только к первому сообщению.
            if (i === 0 && replyToID && state.currentChatId === chatId) {
                clearReply();
            }
            if (i === 0 && attachmentIDs.length > 0) {
                clearPendingAttachments({ deleteUploads: false });
            }
        }
    } catch (error) {
        console.warn('send message failed', error);
        if (state.currentChatId === chatId) {
            input.value = chunks.slice(sent).join('');
            resizeMessageInput();
        }
    } finally {
        state.isSending = false;
    }
}

export function enterEditMode(msgId, currentText) {
    clearReply();
    setAttachmentEnabled(false);
    state.editingMessageId = msgId;

    const input = document.getElementById('msg-input');
    input.value = currentText;
    resizeMessageInput();
    document.getElementById('send-btn').innerText = 'Сохранить';
    document.getElementById('cancel-edit').style.display = 'inline-block';
    input.focus();
}

export function exitEditMode() {
    state.editingMessageId = null;
    setAttachmentEnabled(true);

    const input = document.getElementById('msg-input');
    input.value = '';
    resizeMessageInput();
    document.getElementById('send-btn').innerText = 'Отправить';
    document.getElementById('cancel-edit').style.display = 'none';
}

export function resizeMessageInput() {
    const input = document.getElementById('msg-input');
    if (!input) {
        return;
    }

    input.style.height = 'auto';
    input.style.height = Math.min(input.scrollHeight, 120) + 'px';
}

export function startReply(message) {
    if (state.editingMessageId) {
        exitEditMode();
    }

    state.replyToMessage = {
        id: message.id,
        userId: message.userId,
        userName: message.userName,
        text: message.text,
        attachmentCount: message.attachmentCount || 0
    };

    const author = state.currentUserID && message.userId
        && String(message.userId) === String(state.currentUserID)
        ? 'Я'
        : (message.userName || message.userId);

    document.getElementById('reply-preview-author').textContent = author + ':';
    document.getElementById('reply-preview-text').textContent = message.text
        || (message.attachmentCount > 0 ? 'Вложение' : '');
    document.getElementById('reply-preview').style.display = 'flex';
    document.getElementById('msg-input').focus();
}

export function clearReply() {
    state.replyToMessage = null;

    const preview = document.getElementById('reply-preview');
    if (preview) {
        preview.style.display = 'none';
    }
}

export function focusMessage(messageId) {
    const target = document.getElementById(`msg-${messageId}`);
    if (!target) {
        return;
    }

    target.scrollIntoView({ behavior: 'smooth', block: 'center' });
    target.classList.add('highlight');
    setTimeout(() => target.classList.remove('highlight'), 1200);
}

export async function deleteMessage(messageId) {
    const result = await apiRequest(`/api/chat/messages/${messageId}`, 'DELETE');
    if (result === null) {
        throw new Error('delete message failed');
    }
}

export function appendMessage(payload) {
    const messagesDiv = document.getElementById('messages');
    messagesDiv.querySelectorAll('.messages-empty').forEach(empty => empty.remove());

    const div = createMessageElement(payload);
    messagesDiv.appendChild(div);
    return div;
}

function createMessageElement(payload) {
    const div = document.createElement('div');
    const isOwn = state.currentUserID && payload.userId != null
        && String(payload.userId) === String(state.currentUserID);
    div.className = isOwn ? 'message own' : 'message';
    div.id = `msg-${payload.msgId}`;
    div.dataset.messageId = String(payload.msgId);
    div.dataset.userId = payload.userId == null ? '' : String(payload.userId);
    div.dataset.userName = payload.userName || '';
    div.dataset.forwarded = payload.forwardedFrom ? '1' : '0';

    div.innerHTML = `
        <span class="select-mark" aria-hidden="true">✓</span>
        <div class="message-body">
            <div class="message-author"></div>
            <div class="reply-quote" style="display: none;">
                <div class="reply-quote-author"></div>
                <div class="reply-quote-text"></div>
            </div>
            <div class="forwarded-label" style="display: none;"></div>
            <span class="text-content"></span>
            <div class="message-attachments" hidden></div>
        </div>
    `;

    const avatar = createSenderAvatar(payload.userId, payload.userName);
    div.insertBefore(avatar, div.querySelector('.message-body'));

    if (payload.replyTo) {
        const replyQuote = div.querySelector('.reply-quote');
        const replyAuthor = state.currentUserID && payload.replyTo.userId
            && String(payload.replyTo.userId) === String(state.currentUserID)
            ? 'Я'
            : (payload.replyTo.userName || payload.replyTo.userId);

        replyQuote.style.display = 'block';
        replyQuote.title = 'Перейти к сообщению';
        replyQuote.querySelector('.reply-quote-author').textContent = replyAuthor + ':';
        replyQuote.querySelector('.reply-quote-text').textContent = payload.replyTo.text || 'Вложение';
        replyQuote.addEventListener('click', () => {
            if (!state.selectionMode) {
                focusMessage(payload.replyTo.msgId);
            }
        });
    }

    if (payload.forwardedFrom) {
        const forwardedLabel = div.querySelector('.forwarded-label');
        const forwardedIsCurrentUser = state.currentUserID && payload.forwardedFrom.userId
            && String(payload.forwardedFrom.userId) === String(state.currentUserID);
        const forwardedAuthor = forwardedIsCurrentUser
            ? 'вас'
            : (payload.forwardedFrom.userName || payload.forwardedFrom.userId);

        forwardedLabel.style.display = 'block';
        forwardedLabel.textContent = 'Переслано от ' + forwardedAuthor;
    }

    const authorName = payload.userName || (payload.userId == null ? '' : String(payload.userId));
    const author = div.querySelector('.message-author');
    author.textContent = authorName;
    author.style.color = authorColor(String(payload.userId || authorName));

    div.querySelector('.text-content').textContent = payload.text;
    div.dataset.attachmentCount = String(Array.isArray(payload.attachments) ? payload.attachments.length : 0);
    renderMessageAttachments(
        div.querySelector('.message-attachments'),
        payload.attachments
    );

    return div;
}

// Приглушённый цвет на тёмной стороне палитры: логины различимы,
// но не перетягивают внимание с самих сообщений.
function authorColor(seed) {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }

    return `hsl(${hash % 360} 38% 36%)`;
}

export function appendIncomingMessage(payload) {
    const message = appendMessage({
        msgId: payload.msg_id,
        userId: payload.user_id,
        userName: payload.user_name,
        text: payload.text,
        attachments: payload.attachments,
        replyTo: eventReplyTo(payload.reply_to),
        forwardedFrom: restForwardedFrom(payload.forwarded_from)
    });

    // Своё сообщение прокручиваем вниз только в браузере отправителя.
    // Для остальных участников чата позиция чтения не меняется.
    if (state.currentUserID && payload.user_id
        && String(payload.user_id) === String(state.currentUserID)) {
        scrollMessagesToBottom();
    }

    return message;
}

export function renderHistory(messages) {
    clearMessages();

    if (messages.length === 0) {
        renderMessagesEmpty('Сообщений пока нет', 'Напишите первое сообщение.');
        return;
    }

    // API отдаёт сообщения от новых к старым, а в чате нужен хронологический порядок.
    messages.slice().reverse().forEach(msg => appendMessage(restHistoryPayload(msg)));
}

function renderMessagesEmpty(title, text) {
    const messagesDiv = document.getElementById('messages');
    const empty = document.createElement('div');
    empty.className = 'messages-empty';
    empty.innerHTML = `
        <div class="messages-empty-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24">
                <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
            </svg>
        </div>`;

    const heading = document.createElement('h2');
    heading.textContent = title;
    const description = document.createElement('p');
    description.textContent = text;
    empty.append(heading, description);
    messagesDiv.appendChild(empty);
}

export function prependHistory(messages) {
    const messagesDiv = document.getElementById('messages');
    const previousHeight = messagesDiv.scrollHeight;
    const previousTop = messagesDiv.scrollTop;
    const anchor = messagesDiv.firstChild;

    messages.slice().reverse().forEach(msg => {
        const element = createMessageElement(restHistoryPayload(msg));
        if (anchor) {
            messagesDiv.insertBefore(element, anchor);
        } else {
            messagesDiv.appendChild(element);
        }
    });

    // Сохраняем позицию чтения: новый кусок добавляется выше.
    messagesDiv.scrollTop = previousTop + (messagesDiv.scrollHeight - previousHeight);
}

export function scrollMessagesToBottom() {
    const messagesDiv = document.getElementById('messages');
    messagesDiv.scrollTop = messagesDiv.scrollHeight;
}

export function maybeLoadOlderMessages() {
    const messagesDiv = document.getElementById('messages');
    if (state.hasMoreMessages && messagesDiv.scrollHeight <= messagesDiv.clientHeight) {
        loadOlderMessages();
    }
}

export async function loadOlderMessages() {
    const chatID = state.currentChatId;
    const cursor = state.oldestMessageID;
    if (!chatID || !cursor || !state.hasMoreMessages || state.loadingOlderMessages) {
        return;
    }

    const requestID = state.messageRequestID;
    state.loadingOlderMessages = true;
    let loaded = false;

    try {
        const data = await apiRequest(
            `/api/chat/chats/${chatID}/messages?from=${encodeURIComponent(cursor)}&count=${MESSAGE_PAGE_SIZE}`
        );

        if (state.currentChatId !== chatID || state.messageRequestID !== requestID) {
            return;
        }
        if (!data || !Array.isArray(data.messages)) {
            return;
        }

        loaded = true;
        if (data.messages.length === 0) {
            state.hasMoreMessages = false;
            return;
        }

        prependHistory(data.messages);
        state.oldestMessageID = String(data.messages[data.messages.length - 1].id);
        state.hasMoreMessages = data.messages.length === MESSAGE_PAGE_SIZE;
    } catch (error) {
        console.warn('load older messages failed', error);
    } finally {
        if (state.currentChatId === chatID && state.messageRequestID === requestID) {
            state.loadingOlderMessages = false;
            if (loaded) {
                maybeLoadOlderMessages();
            }
        }
    }
}

function onMessagesScroll() {
    const messagesDiv = document.getElementById('messages');
    if (messagesDiv.scrollTop <= 80) {
        loadOlderMessages();
    }
}

function restHistoryPayload(msg) {
    return {
        msgId: msg.id,
        userId: msg.user_id,
        userName: msg.user_name,
        text: msg.text,
        attachments: msg.attachments,
        replyTo: restReplyTo(msg.reply_to),
        forwardedFrom: restForwardedFrom(msg.forwarded_from)
    };
}

export function clearMessages(placeholder = '') {
    const messagesDiv = document.getElementById('messages');
    messagesDiv.innerHTML = '';

    if (placeholder) {
        const empty = document.createElement('div');
        empty.className = 'messages-empty messages-empty-compact';
        const description = document.createElement('p');
        description.textContent = placeholder;
        empty.appendChild(description);
        messagesDiv.appendChild(empty);
    }
}

export function updateMessageText(msgId, text) {
    const message = document.getElementById(`msg-${msgId}`);
    if (!message) {
        return;
    }

    const textElement = message.querySelector('.text-content');
    if (textElement) {
        textElement.textContent = text;
    }
}

export function removeMessageElement(msgId) {
    const message = document.getElementById(`msg-${msgId}`);
    if (message) {
        message.remove();
    }
}

function messageLength(text) {
    return Array.from(text).length;
}

function splitMessageText(text) {
    const chars = Array.from(text);
    if (chars.length <= MESSAGE_MAX_CHARS) {
        return [text];
    }

    const chunks = [];
    for (let i = 0; i < chars.length; i += MESSAGE_MAX_CHARS) {
        chunks.push(chars.slice(i, i + MESSAGE_MAX_CHARS).join(''));
    }

    return chunks;
}

function restReplyTo(reply) {
    if (!reply) {
        return null;
    }

    return {
        msgId: reply.id,
        userId: reply.user_id,
        userName: reply.user_name,
        text: reply.text,
        attachmentCount: reply.attachment_count || 0
    };
}

function eventReplyTo(reply) {
    if (!reply) {
        return null;
    }

    return {
        msgId: reply.msg_id,
        userId: reply.user_id,
        userName: reply.user_name,
        text: reply.text,
        attachmentCount: reply.attachment_count || 0
    };
}

function restForwardedFrom(forwarded) {
    if (!forwarded) {
        return null;
    }

    return {
        userId: forwarded.user_id,
        userName: forwarded.user_name
    };
}
