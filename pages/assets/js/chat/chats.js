import { apiRequest } from './api.js';
import { resetAttachments } from './attachments.js';
import { createChatAvatar } from './avatars.js';
import { MESSAGE_PAGE_SIZE, state } from './state.js';
import {
    clearMessages,
    clearReply,
    exitEditMode,
    maybeLoadOlderMessages,
    renderHistory,
    resizeMessageInput,
    scrollMessagesToBottom
} from './messages.js';
import { exitSelectionMode } from './forwarding.js';
import { hideMessageContextMenu } from './context-menu.js';
import { updateGroupInfoButton } from './group-info.js';

// Список чатов, фильтры и переход в выбранный чат.

const SELECTED_CHAT_STORAGE_KEY = 'ichat.chat.selectedChatId';

const chatTimeFormatter = new Intl.DateTimeFormat('ru-RU', {
    hour: '2-digit',
    minute: '2-digit'
});

const chatDateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short'
});

const chatFullDateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
    year: 'numeric'
});

export function initChats() {
    document.querySelectorAll('#chat-filters .filter-btn').forEach(button => {
        button.addEventListener('click', () => setChatFilter(button.dataset.filter));
    });
}

export async function loadChats() {
    let url = '/api/chat/chats';
    if (state.currentChatFilter === 'personal' || state.currentChatFilter === 'group') {
        url = `/api/chat/chats?filter=${state.currentChatFilter}`;
    }

    const data = await apiRequest(url);
    if (data && data.chats) {
        state.allChats = data.chats;
        renderChats();

        if (state.currentChatId) {
            const currentChat = state.allChats.find(chat => chat.id === state.currentChatId);
            if (currentChat) {
                updateChatHeading(currentChat);
                updateGroupInfoButton(currentChat);
            }
        }
    }

    return data;
}

export async function restoreSelectedChat() {
    let storedChatID = '';

    try {
        storedChatID = localStorage.getItem(SELECTED_CHAT_STORAGE_KEY) || '';
    } catch (error) {
        console.warn('read selected chat failed', error);
        return false;
    }

    if (!storedChatID) {
        return false;
    }

    const chat = state.allChats.find(item => String(item.id) === storedChatID);
    if (!chat) {
        forgetSelectedChat(storedChatID);
        return false;
    }

    await selectChat(chat.id);
    return true;
}

export function forgetSelectedChat(chatID) {
    try {
        if (localStorage.getItem(SELECTED_CHAT_STORAGE_KEY) === String(chatID)) {
            localStorage.removeItem(SELECTED_CHAT_STORAGE_KEY);
        }
    } catch (error) {
        console.warn('clear selected chat failed', error);
    }
}

function rememberSelectedChat(chatID) {
    try {
        localStorage.setItem(SELECTED_CHAT_STORAGE_KEY, String(chatID));
    } catch (error) {
        console.warn('save selected chat failed', error);
    }
}

function setChatFilter(filter) {
    if (!['all', 'personal', 'group'].includes(filter)) {
        return;
    }

    state.currentChatFilter = filter;

    document.querySelectorAll('#chat-filters .filter-btn').forEach(button => {
        button.classList.toggle('active', button.dataset.filter === filter);
    });

    loadChats();
}

export function renderChats() {
    const list = document.getElementById('chats-list');
    list.innerHTML = '';

    const sortedChats = [...state.allChats].sort((a, b) =>
        new Date(b.last_message_at) - new Date(a.last_message_at)
    );

    if (sortedChats.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'chats-empty';
        empty.innerHTML = `
            <div class="chats-empty-icon" aria-hidden="true">
                <svg viewBox="0 0 24 24">
                    <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
                </svg>
            </div>
            <strong>Пока нет чатов</strong>
            <span>Нажмите «+», чтобы начать общение.</span>`;
        list.appendChild(empty);
        return;
    }

    sortedChats.forEach(chat => {
        const item = document.createElement('div');
        const isActive = chat.id === state.currentChatId;
        item.className = `chat-item ${isActive ? 'active' : ''}`;
        item.tabIndex = 0;
        item.setAttribute('role', 'button');
        if (isActive) {
            item.setAttribute('aria-current', 'true');
        }

        const chatName = chat.name || (chat.is_group ? 'Группа' : 'Личный чат');
        item.setAttribute('aria-label', chatName);
        const avatar = createChatAvatar({
            userID: chat.is_group ? null : chat.interlocutor_id,
            label: chatName,
            isGroup: chat.is_group
        });

        const info = document.createElement('div');
        info.className = 'chat-info';

        const name = document.createElement('strong');
        name.textContent = chatName;

        const time = document.createElement('span');
        time.className = 'chat-time';
        time.textContent = formatChatTime(chat.last_message_at);

        info.appendChild(name);
        info.appendChild(time);
        item.appendChild(avatar);
        item.appendChild(info);
        item.addEventListener('click', () => selectChat(chat.id));
        item.addEventListener('keydown', event => {
            if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                selectChat(chat.id);
            }
        });
        list.appendChild(item);
    });
}

function formatChatTime(value) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    const now = new Date();
    if (date.toDateString() === now.toDateString()) {
        return chatTimeFormatter.format(date);
    }
    if (date.getFullYear() === now.getFullYear()) {
        return chatDateFormatter.format(date);
    }

    return chatFullDateFormatter.format(date);
}

function updateChatHeading(chat) {
    const name = document.getElementById('chat-heading-name');
    const meta = document.getElementById('chat-heading-meta');

    if (!chat) {
        name.textContent = 'Выберите чат';
        meta.textContent = 'Откройте диалог слева';
        document.title = 'iNet';
        return;
    }

    const chatName = chat.name || (chat.is_group ? 'Группа' : 'Личный чат');
    name.textContent = chatName;
    meta.textContent = chat.is_group ? 'Групповой чат' : 'Личный чат';
    document.title = `${chatName} — iNet`;
}

export async function selectChat(chatId) {
    state.currentChatId = chatId;
    rememberSelectedChat(chatId);
    state.messageRequestID += 1;
    state.oldestMessageID = null;
    state.hasMoreMessages = false;
    state.loadingOlderMessages = false;

    resetAttachments();
    exitEditMode();
    clearReply();
    hideMessageContextMenu();
    exitSelectionMode();

    document.getElementById('input-area').style.display = 'flex';
    resizeMessageInput();
    clearMessages('Загрузка сообщений…');
    renderChats();

    const selectedChat = state.allChats.find(chat => chat.id === chatId);
    updateChatHeading(selectedChat || null);
    document.getElementById('messages').classList.toggle(
        'group-chat',
        Boolean(selectedChat && selectedChat.is_group)
    );
    updateGroupInfoButton(selectedChat || null);

    const requestID = state.messageRequestID;
    const data = await apiRequest(
        `/api/chat/chats/${chatId}/messages?count=${MESSAGE_PAGE_SIZE}`
    );

    // Пользователь мог переключиться на другой чат, пока шёл запрос.
    if (state.currentChatId !== chatId || state.messageRequestID !== requestID) {
        return;
    }

    if (!data || !data.messages) {
        clearMessages('Не удалось загрузить сообщения.');
        return;
    }

    renderHistory(data.messages);
    state.oldestMessageID = data.messages.length > 0
        ? String(data.messages[data.messages.length - 1].id)
        : null;
    state.hasMoreMessages = data.messages.length === MESSAGE_PAGE_SIZE;

    scrollMessagesToBottom();
    maybeLoadOlderMessages();
}
