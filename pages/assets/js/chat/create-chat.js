import { loadChats, selectChat } from './chats.js';

// Создание чата: меню выбора типа и отдельные модалки для личного
// и группового чата.

let isCreatingChat = false;

export function initCreateChat() {
    const newChatButton = document.getElementById('new-chat-btn');
    const newChatMenu = document.getElementById('new-chat-menu');

    newChatButton.addEventListener('click', (event) => {
        // document click ниже не должен закрывать только что открытое меню.
        event.stopPropagation();
        newChatMenu.classList.toggle('active');
    });

    document.getElementById('new-personal-chat-btn').addEventListener('click', () => {
        closeNewChatMenu();
        openPersonalChatModal();
    });

    document.getElementById('new-group-chat-btn').addEventListener('click', () => {
        closeNewChatMenu();
        openGroupChatModal();
    });

    document.addEventListener('click', (event) => {
        if (!(event.target instanceof Element) || !newChatMenu.contains(event.target)) {
            closeNewChatMenu();
        }
    });

    document.addEventListener('keydown', (event) => {
        if (event.key !== 'Escape') {
            return;
        }

        closeNewChatMenu();
        closeModal('create-personal-chat-modal');
        closeModal('create-group-chat-modal');
    });

    initModal('create-personal-chat-modal', 'create-personal-chat-cancel-btn');
    initModal('create-group-chat-modal', 'create-group-chat-cancel-btn');

    document.getElementById('create-personal-chat-submit-btn').addEventListener('click', submitCreatePersonalChat);
    document.getElementById('create-group-chat-submit-btn').addEventListener('click', submitCreateGroupChat);

    // В личном чате Enter сразу создаёт чат. В групповом textarea
    // Enter оставляем для переноса строки.
    document.getElementById('personal-chat-user-input').addEventListener('keydown', (event) => {
        if (event.key === 'Enter' && !event.isComposing) {
            event.preventDefault();
            submitCreatePersonalChat();
        }
    });
}

function initModal(modalID, cancelButtonID) {
    const modal = document.getElementById(modalID);

    document.getElementById(cancelButtonID).addEventListener('click', () => closeModal(modalID));
    modal.addEventListener('click', (event) => {
        if (event.target === event.currentTarget) {
            closeModal(modalID);
        }
    });
}

function closeNewChatMenu() {
    document.getElementById('new-chat-menu').classList.remove('active');
}

function openPersonalChatModal() {
    const input = document.getElementById('personal-chat-user-input');
    input.value = '';

    openModal('create-personal-chat-modal');
    input.focus();
}

function openGroupChatModal() {
    document.getElementById('group-chat-name-input').value = '';
    document.getElementById('group-chat-users-input').value = '';

    openModal('create-group-chat-modal');
    document.getElementById('group-chat-name-input').focus();
}

function openModal(modalID) {
    document.getElementById(modalID).style.display = 'flex';
}

function closeModal(modalID) {
    document.getElementById(modalID).style.display = 'none';
}

async function submitCreatePersonalChat() {
    if (isCreatingChat) {
        return;
    }

    const userName = document.getElementById('personal-chat-user-input').value.trim();
    if (!userName) {
        alert('Укажите имя пользователя.');
        return;
    }

    await createChat(
        '/api/chat/chats/personal',
        { user_name: userName },
        'create-personal-chat-modal'
    );
}

async function submitCreateGroupChat() {
    if (isCreatingChat) {
        return;
    }

    const name = document.getElementById('group-chat-name-input').value.trim();
    if (!name) {
        alert('Укажите название группового чата.');
        return;
    }

    const userNames = document.getElementById('group-chat-users-input').value
        .split(/\r?\n/)
        .map(user => user.trim())
        .filter(user => user.length > 0);

    if (userNames.length === 0) {
        alert('Укажите хотя бы одно имя пользователя.');
        return;
    }

    await createChat(
        '/api/chat/chats/group',
        { name, user_names: userNames },
        'create-group-chat-modal'
    );
}

async function createChat(url, body, modalID) {
    isCreatingChat = true;

    try {
        const response = await window.auth.apiFetch(url, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body)
        });

        if (!response || !response.ok) {
            const errorText = response ? await response.text() : '';
            alert(errorText || 'Не удалось создать чат.');
            return;
        }

        const locationHeader = response.headers.get('Location');
        closeModal(modalID);
        await loadChats();

        const chatId = chatIdFromLocation(locationHeader);
        if (chatId) {
            await selectChat(chatId);
        }
    } catch (error) {
        console.error(error);
        alert('Произошла ошибка при создании чата.');
    } finally {
        isCreatingChat = false;
    }
}

function chatIdFromLocation(locationHeader) {
    if (!locationHeader) {
        return null;
    }

    const parts = locationHeader.split('/');
    return parts[parts.length - 1] || null;
}
