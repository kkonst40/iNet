import { state } from './state.js';
import {
    deleteMessage,
    enterEditMode,
    startReply
} from './messages.js';
import {
    enterSelectionMode,
    openForwardModal,
    toggleMessageSelection
} from './forwarding.js';
import { canDeleteOtherMessage } from './group-info.js';

// Контекстное меню сообщения и выбор сообщений кликом.

let contextMessage = null;

export function initContextMenu() {
    const messagesDiv = document.getElementById('messages');
    messagesDiv.addEventListener('contextmenu', onMessageContextMenu);
    messagesDiv.addEventListener('click', onMessagesClick);

    document.getElementById('ctx-reply').addEventListener('click', () => {
        if (!contextMessage) {
            return;
        }

        const message = contextMessage;
        hideMessageContextMenu();
        startReply(message);
    });

    document.getElementById('ctx-forward').addEventListener('click', () => {
        if (!contextMessage) {
            return;
        }

        const messageID = contextMessage.id;
        hideMessageContextMenu();
        openForwardModal([messageID]);
    });

    document.getElementById('ctx-select').addEventListener('click', () => {
        if (!contextMessage) {
            return;
        }

        const messageID = contextMessage.id;
        hideMessageContextMenu();
        enterSelectionMode(messageID);
    });

    document.getElementById('ctx-edit').addEventListener('click', () => {
        if (!contextMessage || !contextMessage.isOwn || contextMessage.isForwarded) {
            return;
        }

        const message = contextMessage;
        hideMessageContextMenu();
        enterEditMode(message.id, message.text, message.attachmentCount);
    });

    document.getElementById('ctx-delete').addEventListener('click', async () => {
        if (!contextMessage || !contextMessage.canDelete) {
            return;
        }

        const messageID = contextMessage.id;
        hideMessageContextMenu();

        try {
            await deleteMessage(messageID);
        } catch (error) {
            console.warn('delete message failed', error);
            alert('Не удалось удалить сообщение.');
        }
    });

    document.addEventListener('click', hideMessageContextMenu);
    document.addEventListener('contextmenu', (event) => {
        if (!(event.target instanceof Element) || !event.target.closest('.message')) {
            hideMessageContextMenu();
        }
    });
    document.addEventListener('scroll', hideMessageContextMenu, true);
    window.addEventListener('resize', hideMessageContextMenu);
}

export function hideMessageContextMenu() {
    const menu = document.getElementById('msg-context-menu');
    if (menu) {
        menu.style.display = 'none';
    }
    contextMessage = null;
}

function onMessageContextMenu(event) {
    if (!(event.target instanceof Element)) {
        return;
    }

    const messageElement = event.target.closest('.message');
    if (!messageElement) {
        return;
    }

    event.preventDefault();

    if (state.selectionMode) {
        return;
    }

    showMessageContextMenu(event, messageFromElement(messageElement));
}

function onMessagesClick(event) {
    if (!(event.target instanceof Element)) {
        return;
    }

    const messageElement = event.target.closest('.message');
    if (!messageElement) {
        return;
    }

    const messageID = messageElement.dataset.messageId;
    if (!messageID) {
        return;
    }

    if (state.selectionMode) {
        event.preventDefault();
        toggleMessageSelection(messageID);
        return;
    }

    if (event.ctrlKey || event.metaKey) {
        event.preventDefault();
        enterSelectionMode(messageID);
    }
}

function messageFromElement(element) {
    const isOwn = Boolean(
        state.currentUserID
        && element.dataset.userId
        && String(element.dataset.userId) === String(state.currentUserID)
    );

    return {
        id: element.dataset.messageId,
        userId: element.dataset.userId,
        userName: element.dataset.userName,
        text: element.querySelector('.text-content')?.textContent || '',
        attachmentCount: Number(element.dataset.attachmentCount || 0),
        isOwn,
        canDelete: isOwn || canDeleteOtherMessage(element.dataset.userId),
        isForwarded: element.dataset.forwarded === '1'
    };
}

function showMessageContextMenu(event, message) {
    contextMessage = message;

    document.getElementById('ctx-reply').style.display = 'block';
    document.getElementById('ctx-forward').style.display = 'block';
    document.getElementById('ctx-select').style.display = 'block';
    document.getElementById('ctx-edit').style.display = message.isOwn && !message.isForwarded ? 'block' : 'none';
    document.getElementById('ctx-delete').style.display = message.canDelete ? 'block' : 'none';

    const menu = document.getElementById('msg-context-menu');
    menu.style.display = 'block';

    const rect = menu.getBoundingClientRect();
    const left = Math.min(event.clientX, window.innerWidth - rect.width - 8);
    const top = Math.min(event.clientY, window.innerHeight - rect.height - 8);

    menu.style.left = `${Math.max(8, left)}px`;
    menu.style.top = `${Math.max(8, top)}px`;
}
