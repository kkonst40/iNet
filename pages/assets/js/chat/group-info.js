import { createSenderAvatar } from './avatars.js';
import { state } from './state.js';

// Модальное окно группы: фото-заглушка и управление участниками.

const ROLE_RANK = {
    common: 0,
    admin: 1,
    owner: 2
};

const ROLE_LABELS = {
    common: 'Участник',
    admin: 'Админ',
    owner: 'Владелец'
};

const elements = {
    button: document.getElementById('group-info-btn'),
    buttonAvatar: document.getElementById('group-info-avatar'),
    buttonName: document.getElementById('group-info-name'),
    modal: document.getElementById('group-info-modal'),
    title: document.getElementById('group-info-title'),
    photoPreview: document.getElementById('group-photo-preview'),
    photoChangeButton: document.getElementById('group-photo-change-btn'),
    membersList: document.getElementById('group-members-list'),
    membersCount: document.getElementById('group-members-count'),
    status: document.getElementById('group-info-status'),
    closeButtons: [
        document.getElementById('group-info-close'),
        document.getElementById('group-info-close-btn')
    ]
};

let currentChat = null;
let members = [];
let membersChatID = null;
let membersByID = new Map();
let currentUserRole = null;
let membersPromise = null;
let membersRequestID = 0;
let membersLoading = false;
let actionLoading = false;

export function initGroupInfo() {
    elements.button.addEventListener('click', openGroupInfo);
    elements.closeButtons.forEach(button => button.addEventListener('click', closeGroupInfoModal));
    elements.modal.addEventListener('click', event => {
        if (event.target === elements.modal) {
            closeGroupInfoModal();
        }
    });
    document.addEventListener('keydown', event => {
        if (event.key === 'Escape' && isOpen()) {
            closeGroupInfoModal();
        }
    });
}

export function updateGroupInfoButton(chat) {
    const nextChat = chat && chat.is_group ? chat : null;
    const previousID = currentChat ? currentChat.id : null;
    const changed = String(previousID || '') !== String(nextChat ? nextChat.id : '');

    currentChat = nextChat;

    if (!currentChat) {
        resetMemberCache();
        elements.button.hidden = true;
        if (isOpen()) {
            closeGroupInfoModal();
        }
        return;
    }

    if (changed) {
        resetMemberCache();
        preloadMembers(currentChat.id).catch(error => {
            console.warn('preload group members failed', error);
        });
    }

    if (changed && isOpen()) {
        closeGroupInfoModal();
    }

    elements.button.hidden = false;
    elements.buttonName.textContent = 'О группе';
    elements.button.title = `Информация о группе «${currentChat.name || 'Группа'}»`;
    renderGroupAvatar(elements.buttonAvatar, currentChat.name);

    if (isOpen()) {
        elements.title.textContent = currentChat.name || 'О группе';
        renderGroupAvatar(elements.photoPreview, currentChat.name);
    }
}

// Нужен контекстному меню сообщений: можно ли удалить чужое сообщение.
export function canDeleteOtherMessage(userID) {
    if (!currentChat || !currentUserRole || !userID) {
        return false;
    }

    const member = membersByID.get(String(userID));
    if (!member) {
        return false;
    }

    const myRank = ROLE_RANK[currentUserRole] ?? -1;
    const memberRank = ROLE_RANK[member.role] ?? -1;
    return myRank > memberRank;
}

async function openGroupInfo() {
    if (!currentChat) {
        return;
    }

    elements.modal.classList.add('active');
    elements.modal.setAttribute('aria-hidden', 'false');
    document.body.style.overflow = 'hidden';

    elements.title.textContent = currentChat.name || 'О группе';
    renderGroupAvatar(elements.photoPreview, currentChat.name);
    setStatus('');
    elements.photoChangeButton.hidden = true;
    elements.photoChangeButton.disabled = true;
    elements.photoChangeButton.title = 'Функционал в разработке';
    renderMembersMessage('Загрузка участников…');

    try {
        await loadMembers();
    } catch (error) {
        console.warn('load group members failed', error);
        renderMembersMessage('Не удалось загрузить участников.');
        setStatus(error.message || 'Ошибка загрузки участников.', 'error');
    }
}

function closeGroupInfoModal() {
    elements.modal.classList.remove('active');
    elements.modal.setAttribute('aria-hidden', 'true');
    document.body.style.overflow = '';
    setStatus('');
    membersLoading = false;
    actionLoading = false;
}

async function loadMembers() {
    if (!currentChat || membersLoading) {
        return;
    }

    const chatID = currentChat.id;
    membersLoading = true;

    try {
        await preloadMembers(chatID);
        if (!isOpen() || !currentChat || String(currentChat.id) !== String(chatID)) {
            return;
        }
        if (membersChatID === String(chatID)) {
            renderMembers();
        }
    } finally {
        if (currentChat && String(currentChat.id) === String(chatID)) {
            membersLoading = false;
        }
    }
}

function preloadMembers(chatID) {
    const normalizedChatID = String(chatID);

    if (membersChatID === normalizedChatID && members.length > 0) {
        return Promise.resolve(members);
    }
    if (membersPromise && membersChatID === normalizedChatID) {
        return membersPromise;
    }

    resetMemberCache();
    membersChatID = normalizedChatID;
    const requestID = membersRequestID;

    membersPromise = fetchMembers(chatID)
        .then(list => {
            if (requestID !== membersRequestID) {
                return list;
            }

            applyMembers(chatID, list);
            if (isOpen()) {
                renderMembers();
            }
            return list;
        })
        .finally(() => {
            if (requestID === membersRequestID) {
                membersPromise = null;
            }
        });

    return membersPromise;
}

async function fetchMembers(chatID) {
    const response = await window.auth.apiFetch(`/api/chat/chatusers/${chatID}`);
    if (!response.ok) {
        throw new Error(await readError(response));
    }

    const data = await response.json();
    return Array.isArray(data.users) ? data.users : [];
}

function applyMembers(chatID, list) {
    if (!currentChat || String(currentChat.id) !== String(chatID)) {
        return;
    }

    members = list;
    membersChatID = String(chatID);
    membersByID = new Map(members.map(member => [String(member.id), member]));

    const me = members.find(member => String(member.id) === String(state.currentUserID));
    currentUserRole = me ? me.role : null;
}

function resetMemberCache() {
    membersRequestID += 1;
    members = [];
    membersChatID = null;
    membersByID = new Map();
    currentUserRole = null;
    membersPromise = null;
}

function renderMembers() {
    const me = members.find(member => String(member.id) === String(state.currentUserID));
    const canManage = me && (me.role === 'owner' || me.role === 'admin');

    elements.photoChangeButton.hidden = !canManage;

    const sortedMembers = [...members].sort((left, right) => {
        const rankDiff = (ROLE_RANK[right.role] || 0) - (ROLE_RANK[left.role] || 0);
        if (rankDiff !== 0) {
            return rankDiff;
        }

        return displayName(left).localeCompare(displayName(right), 'ru');
    });

    elements.membersCount.textContent = `(${sortedMembers.length})`;
    elements.membersList.innerHTML = '';

    if (sortedMembers.length === 0) {
        renderMembersMessage('В группе пока нет участников.');
        return;
    }

    sortedMembers.forEach(member => {
        const row = document.createElement('div');
        row.className = 'group-member';

        const userName = displayName(member);
        const avatar = createSenderAvatar(member.id, userName);

        const info = document.createElement('div');
        info.className = 'group-member-info';

        const name = document.createElement('strong');
        name.textContent = userName
            + (String(member.id) === String(state.currentUserID) ? ' (вы)' : '');
        name.title = userName;

        const role = document.createElement('span');
        role.className = 'group-member-role';
        role.textContent = ROLE_LABELS[member.role] || member.role;

        info.appendChild(name);
        info.appendChild(role);
        row.appendChild(avatar);
        row.appendChild(info);

        if (canKick(member, me)) {
            const kickButton = document.createElement('button');
            kickButton.type = 'button';
            kickButton.className = 'group-member-kick';
            kickButton.textContent = 'Исключить';
            kickButton.title = `Исключить ${userName} из группы`;
            kickButton.addEventListener('click', () => kickMember(member));
            row.appendChild(kickButton);
        }

        elements.membersList.appendChild(row);
    });
}

function canKick(member, me) {
    if (!me) {
        return false;
    }
    if (String(member.id) === String(state.currentUserID)) {
        return false;
    }

    const myRank = ROLE_RANK[me.role] ?? -1;
    const memberRank = ROLE_RANK[member.role] ?? -1;
    return myRank > memberRank;
}

async function kickMember(member) {
    if (!currentChat || actionLoading) {
        return;
    }

    const userName = displayName(member);
    if (!confirm(`Исключить ${userName} из группы?`)) {
        return;
    }

    actionLoading = true;
    setStatus(`Исключение ${userName}…`, 'pending');

    try {
        const response = await window.auth.apiFetch(
            `/api/chat/chatusers/${currentChat.id}/${member.id}`,
            { method: 'DELETE' }
        );
        if (!response.ok) {
            throw new Error(await readError(response));
        }

        await loadMembers();
        setStatus(`${userName} исключён из группы.`, 'success');
    } catch (error) {
        console.warn('kick group member failed', error);
        setStatus(error.message || 'Не удалось исключить участника.', 'error');
    } finally {
        actionLoading = false;
    }
}

function renderMembersMessage(text) {
    elements.membersCount.textContent = '';
    elements.membersList.innerHTML = '';

    const message = document.createElement('div');
    message.className = 'group-members-empty';
    message.textContent = text;
    elements.membersList.appendChild(message);
}

function setStatus(text, kind = '') {
    elements.status.textContent = text;
    elements.status.className = 'group-info-status' + (kind ? ` ${kind}` : '');
}

function displayName(member) {
    return member.nickname || member.user_name || String(member.id);
}

function renderGroupAvatar(element, name) {
    const label = (name || 'Группа').trim() || 'Группа';
    element.textContent = firstLetter(label);
    element.style.backgroundColor = groupColor(label);
}

function firstLetter(value) {
    const chars = Array.from(value);
    return chars.length > 0 ? chars[0].toUpperCase() : '?';
}

function groupColor(seed) {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }

    return `hsl(${hash % 360} 38% 36%)`;
}

function isOpen() {
    return elements.modal.classList.contains('active');
}

async function readError(response) {
    let text = '';
    try {
        text = await response.text();
    } catch (error) {
        console.warn('read group error failed', error);
    }

    text = text.trim();
    if (!text) {
        return `Ошибка ${response.status}`;
    }

    try {
        const data = JSON.parse(text);
        return data.message || text;
    } catch (error) {
        return text;
    }
}
