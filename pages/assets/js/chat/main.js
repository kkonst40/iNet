import { state } from './state.js';
import { initAttachments } from './attachments.js';
import {
    forgetSelectedChat,
    initChats,
    loadChats,
    renderChats,
    restoreSelectedChat
} from './chats.js';
import {
    appendIncomingMessage,
    initMessages,
    removeMessageElement,
    updateMessageText
} from './messages.js';
import {
    closeForwardModal,
    exitSelectionMode,
    initForwarding,
    isForwardModalOpen,
    removeFromSelection
} from './forwarding.js';
import { hideMessageContextMenu, initContextMenu } from './context-menu.js';
import { initCreateChat } from './create-chat.js';
import { initGroupInfo } from './group-info.js';

// Точка входа страницы чата: инициализация модулей, авторизация и WebSocket.

async function start() {
    initChats();
    initMessages();
    initAttachments();
    initForwarding({ onForwarded: loadChats });
    initContextMenu();
    initCreateChat();
    initGroupInfo();

    document.addEventListener('keydown', handleGlobalKeydown);

    const authenticated = await loadCurrentUserID();
    if (!authenticated) {
        return;
    }

    const chats = await loadChats();
    if (chats && Array.isArray(chats.chats)) {
        await restoreSelectedChat();
    }
    connectWebSocket();
}

async function loadCurrentUserID() {
    try {
        // apiFetch обновит access-токен, если он истёк.
        const response = await window.auth.apiFetch('/api/sso/me');
        if (response.status === 401) {
            return false;
        }

        state.currentUserID = window.auth.getUserID();

        return window.auth.token !== null;
    } catch (error) {
        console.warn('failed to resolve current user', error);
        return false;
    }
}

async function connectWebSocket() {
    try {
        // Тикет одноразовый и живёт ~30 секунд, на каждый (ре)коннект
        // берём новый.
        state.socket = await window.auth.openWebSocket('/ws/');
    } catch (error) {
        // Сеть могла моргнуть — попробуем ещё раз; если сессия
        // умерла, auth уже увёл нас на страницу логина.
        if (error && error.authFailed) {
            return;
        }

        setTimeout(connectWebSocket, 3000);
        return;
    }

    state.socket.onmessage = (event) => {
        try {
            handleServerEvent(JSON.parse(event.data));
        } catch (error) {
            console.warn('failed to handle socket event', error);
        }
    };
    state.socket.onclose = () => setTimeout(connectWebSocket, 3000);
}

function handleServerEvent(event) {
    if (event.type === 'CREATE_MESSAGE') {
        const chat = state.allChats.find(item => item.id === event.chat_id);
        if (chat) {
            chat.last_message_at = new Date().toISOString();
            renderChats();
        }

        if (event.chat_id === state.currentChatId) {
            appendIncomingMessage(event.payload);
        }
    }

    if (event.chat_id === state.currentChatId) {
        if (event.type === 'UPDATE_MESSAGE') {
            updateMessageText(event.payload.msg_id, event.payload.text);
        }
        if (event.type === 'DELETE_MESSAGE') {
            removeMessageElement(event.payload.msg_id);
            removeFromSelection(event.payload.msg_id);
        }
    }

    if (['CREATE_CHAT', 'DELETE_CHAT', 'UPDATE_CHAT'].includes(event.type)) {
        if (event.type === 'DELETE_CHAT') {
            forgetSelectedChat(event.chat_id);
        }
        loadChats();
    }
}

function handleGlobalKeydown(event) {
    if (event.key !== 'Escape') {
        return;
    }

    hideMessageContextMenu();

    if (isForwardModalOpen()) {
        closeForwardModal();
        return;
    }

    exitSelectionMode();
}

start();
