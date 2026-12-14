import { apiRequest, forwardMessage } from './api.js';
import { state } from './state.js';

// Выделение сообщений и модальное окно пересылки в выбранный чат.

let onForwarded = null;

export function initForwarding(options = {}) {
    onForwarded = options.onForwarded || null;

    document.getElementById('selection-forward-btn').addEventListener('click', openForwardModalForSelection);
    document.getElementById('selection-cancel-btn').addEventListener('click', exitSelectionMode);
    document.getElementById('forward-cancel-btn').addEventListener('click', closeForwardModal);
    document.getElementById('forward-submit-btn').addEventListener('click', submitForward);

    document.getElementById('forward-modal').addEventListener('click', (event) => {
        if (event.target === event.currentTarget) {
            closeForwardModal();
        }
    });
}

export function isForwardModalOpen() {
    return document.getElementById('forward-modal').style.display === 'flex';
}

export function enterSelectionMode(messageID) {
    state.selectionMode = true;
    document.getElementById('messages').classList.add('selection-mode');
    document.getElementById('selection-bar').classList.add('active');

    if (messageID) {
        const id = String(messageID);
        state.selectedMessageIDs.add(id);
        const element = document.getElementById(`msg-${id}`);
        if (element) {
            element.classList.add('selected');
        }
    }

    updateSelectionBar();
}

export function exitSelectionMode() {
    state.selectionMode = false;
    state.selectedMessageIDs.clear();

    const messagesDiv = document.getElementById('messages');
    if (messagesDiv) {
        messagesDiv.classList.remove('selection-mode');
        messagesDiv.querySelectorAll('.message.selected').forEach(element => {
            element.classList.remove('selected');
        });
    }

    document.getElementById('selection-bar').classList.remove('active');
    updateSelectionBar();
}

export function toggleMessageSelection(messageID) {
    const id = String(messageID);
    const element = document.getElementById(`msg-${id}`);

    if (state.selectedMessageIDs.has(id)) {
        state.selectedMessageIDs.delete(id);
        if (element) {
            element.classList.remove('selected');
        }
    } else {
        state.selectedMessageIDs.add(id);
        if (element) {
            element.classList.add('selected');
        }
    }

    updateSelectionBar();
}

export function removeFromSelection(messageID) {
    if (state.selectedMessageIDs.delete(String(messageID))) {
        updateSelectionBar();
    }
}

function updateSelectionBar() {
    const count = state.selectedMessageIDs.size;
    const forwardButton = document.getElementById('selection-forward-btn');

    document.getElementById('selection-count').textContent = `Выбрано: ${count}`;
    forwardButton.textContent = count > 0 ? `Переслать (${count})` : 'Переслать';
    forwardButton.disabled = count === 0;
}

function selectedMessageIDsInOrder() {
    // DOM-порядок совпадает с хронологическим: старые сообщения выше.
    return Array.from(document.querySelectorAll('#messages .message.selected'))
        .map(element => element.dataset.messageId)
        .filter(Boolean);
}

function openForwardModalForSelection() {
    const messageIDs = selectedMessageIDsInOrder();
    if (messageIDs.length === 0) {
        return;
    }

    openForwardModal(messageIDs);
}

export async function openForwardModal(messageIDs) {
    const ids = [...new Set(messageIDs.map(String))];
    if (ids.length === 0) {
        return;
    }

    state.forwardMessageIDs = ids;
    state.forwardTargetChatID = null;
    state.forwardInProgress = false;

    document.getElementById('forward-modal-title').textContent = ids.length === 1
        ? 'Переслать сообщение'
        : `Переслать сообщения (${ids.length})`;

    const submitButton = document.getElementById('forward-submit-btn');
    submitButton.disabled = true;
    submitButton.textContent = 'Переслать';

    const errorElement = document.getElementById('forward-error');
    errorElement.style.display = 'none';
    errorElement.textContent = '';

    document.getElementById('forward-modal').style.display = 'flex';
    await loadForwardChats();
}

async function loadForwardChats() {
    const requestID = ++state.forwardChatsRequestID;
    const list = document.getElementById('forward-chat-list');
    list.innerHTML = '';

    const loading = document.createElement('div');
    loading.className = 'forward-empty';
    loading.textContent = 'Загрузка чатов...';
    list.appendChild(loading);

    const data = await apiRequest('/api/chat/chats');

    // Пока шёл запрос, модальное окно могли закрыть или открыть заново.
    if (requestID !== state.forwardChatsRequestID || !isForwardModalOpen()) {
        return;
    }

    list.innerHTML = '';

    if (!data || !Array.isArray(data.chats)) {
        const error = document.createElement('div');
        error.className = 'forward-empty';
        error.textContent = 'Не удалось загрузить чаты.';
        list.appendChild(error);
        return;
    }

    if (data.chats.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'forward-empty';
        empty.textContent = 'У вас пока нет чатов.';
        list.appendChild(empty);
        return;
    }

    const sortedChats = [...data.chats].sort((a, b) =>
        new Date(b.last_message_at) - new Date(a.last_message_at)
    );

    sortedChats.forEach(chat => {
        const item = document.createElement('div');
        item.className = 'forward-chat-item';
        item.dataset.chatId = String(chat.id);

        const name = document.createElement('div');
        name.className = 'forward-chat-name';
        name.textContent = chat.name || 'Без названия';

        const meta = document.createElement('div');
        meta.className = 'forward-chat-meta';
        const typeLabel = chat.is_group ? 'Групповой чат' : 'Личный чат';
        const dateLabel = chat.last_message_at
            ? new Date(chat.last_message_at).toLocaleString()
            : '';
        meta.textContent = dateLabel ? `${typeLabel} · ${dateLabel}` : typeLabel;

        item.appendChild(name);
        item.appendChild(meta);
        item.addEventListener('click', () => selectForwardChat(chat.id));
        list.appendChild(item);
    });
}

function selectForwardChat(chatID) {
    if (state.forwardInProgress) {
        return;
    }

    state.forwardTargetChatID = String(chatID);

    document.querySelectorAll('#forward-chat-list .forward-chat-item').forEach(item => {
        item.classList.toggle('selected', item.dataset.chatId === state.forwardTargetChatID);
    });

    document.getElementById('forward-submit-btn').disabled = false;
}

export function closeForwardModal() {
    if (state.forwardInProgress) {
        return;
    }

    state.forwardChatsRequestID++;
    document.getElementById('forward-modal').style.display = 'none';
    document.getElementById('forward-chat-list').innerHTML = '';
    state.forwardMessageIDs = [];
    state.forwardTargetChatID = null;
}

async function submitForward() {
    if (state.forwardInProgress || !state.forwardTargetChatID || state.forwardMessageIDs.length === 0) {
        return;
    }

    const targetChatID = state.forwardTargetChatID;
    const total = state.forwardMessageIDs.length;
    const submitButton = document.getElementById('forward-submit-btn');
    const errorElement = document.getElementById('forward-error');

    state.forwardInProgress = true;
    submitButton.disabled = true;
    submitButton.textContent = 'Пересылка...';
    errorElement.style.display = 'none';
    errorElement.textContent = '';

    let sent = 0;

    try {
        // Отправляем строго последовательно, чтобы в целевом чате
        // сообщения сохранили исходный порядок.
        for (; sent < state.forwardMessageIDs.length; sent++) {
            await forwardMessage(targetChatID, state.forwardMessageIDs[sent]);
        }
    } catch (error) {
        console.warn('forward message failed', error);

        // Успешно пересланные не повторяем при следующей попытке
        // и снимаем с них выделение, чтобы не переслать их случайно ещё раз.
        const forwardedIDs = state.forwardMessageIDs.slice(0, sent);
        state.forwardMessageIDs = state.forwardMessageIDs.slice(sent);
        forwardedIDs.forEach(id => {
            state.selectedMessageIDs.delete(String(id));
            const element = document.getElementById(`msg-${id}`);
            if (element) {
                element.classList.remove('selected');
            }
        });
        updateSelectionBar();

        state.forwardInProgress = false;
        submitButton.textContent = 'Переслать';
        submitButton.disabled = state.forwardMessageIDs.length === 0;
        errorElement.textContent =
            `Не удалось переслать сообщения (отправлено ${sent} из ${total}). Попробуйте ещё раз.`;
        errorElement.style.display = 'block';
        return;
    }

    state.forwardInProgress = false;
    submitButton.textContent = 'Переслать';
    closeForwardModal();
    exitSelectionMode();

    if (onForwarded) {
        onForwarded();
    }
}
