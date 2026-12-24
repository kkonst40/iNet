import { useEffect, useRef } from 'react';
import { Avatar } from '../../components/Avatar';
import { firstLetter, groupColor } from '../../lib/format';
import type { Chat, ChatUser } from '../../lib/types';

interface CreateChatModalsProps {
    personalOpen: boolean;
    personalValue: string;
    onPersonalChange: (value: string) => void;
    onPersonalSubmit: () => void;
    onClosePersonal: () => void;
    groupOpen: boolean;
    groupName: string;
    onGroupNameChange: (value: string) => void;
    groupUsers: string;
    onGroupUsersChange: (value: string) => void;
    onGroupSubmit: () => void;
    onCloseGroup: () => void;
}

export function CreateChatModals({
    personalOpen,
    personalValue,
    onPersonalChange,
    onPersonalSubmit,
    onClosePersonal,
    groupOpen,
    groupName,
    onGroupNameChange,
    groupUsers,
    onGroupUsersChange,
    onGroupSubmit,
    onCloseGroup,
}: CreateChatModalsProps) {
    const personalInputRef = useRef<HTMLInputElement>(null);
    const groupNameInputRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        if (personalOpen) {
            personalInputRef.current?.focus();
        }
    }, [personalOpen]);

    useEffect(() => {
        if (groupOpen) {
            groupNameInputRef.current?.focus();
        }
    }, [groupOpen]);

    return (
        <>
            <div
                id="create-personal-chat-modal"
                className="modal-backdrop"
                style={{ display: personalOpen ? 'flex' : 'none' }}
                onClick={(event) => {
                    if (event.target === event.currentTarget) {
                        onClosePersonal();
                    }
                }}
            >
                <div className="modal-window">
                    <h3>Новый личный чат</h3>
                    <div className="modal-row">
                        <label htmlFor="personal-chat-user-input">Логин пользователя</label>
                        <input
                            type="text"
                            id="personal-chat-user-input"
                            placeholder="username"
                            autoComplete="off"
                            ref={personalInputRef}
                            value={personalValue}
                            onChange={event => onPersonalChange(event.target.value)}
                            onKeyDown={(event) => {
                                if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
                                    event.preventDefault();
                                    onPersonalSubmit();
                                }
                            }}
                        />
                    </div>
                    <div className="modal-actions">
                        <button
                            type="button"
                            id="create-personal-chat-cancel-btn"
                            onClick={onClosePersonal}
                        >
                            Отмена
                        </button>
                        <button
                            type="button"
                            id="create-personal-chat-submit-btn"
                            onClick={onPersonalSubmit}
                        >
                            Создать
                        </button>
                    </div>
                </div>
            </div>

            <div
                id="create-group-chat-modal"
                className="modal-backdrop"
                style={{ display: groupOpen ? 'flex' : 'none' }}
                onClick={(event) => {
                    if (event.target === event.currentTarget) {
                        onCloseGroup();
                    }
                }}
            >
                <div className="modal-window">
                    <h3>Новый групповой чат</h3>
                    <div className="modal-row">
                        <label htmlFor="group-chat-name-input">Название группового чата</label>
                        <input
                            type="text"
                            id="group-chat-name-input"
                            placeholder="Название чата"
                            ref={groupNameInputRef}
                            value={groupName}
                            onChange={event => onGroupNameChange(event.target.value)}
                        />
                    </div>
                    <div className="modal-row">
                        <label htmlFor="group-chat-users-input">
                            Логины пользователей (каждый с новой строки)
                        </label>
                        <textarea
                            id="group-chat-users-input"
                            rows={3}
                            placeholder={'user1\nuser2\nuser3'}
                            value={groupUsers}
                            onChange={event => onGroupUsersChange(event.target.value)}
                        />
                    </div>
                    <div className="modal-actions">
                        <button
                            type="button"
                            id="create-group-chat-cancel-btn"
                            onClick={onCloseGroup}
                        >
                            Отмена
                        </button>
                        <button
                            type="button"
                            id="create-group-chat-submit-btn"
                            onClick={onGroupSubmit}
                        >
                            Создать
                        </button>
                    </div>
                </div>
            </div>
        </>
    );
}

export interface ForwardListState {
    status: 'idle' | 'loading' | 'error' | 'ready';
    chats: Chat[];
}

interface ForwardModalProps {
    open: boolean;
    title: string;
    list: ForwardListState;
    targetChatID: string | null;
    messageCount: number;
    submitting: boolean;
    error: string;
    onSelectChat: (chatID: string) => void;
    onSubmit: () => void;
    onClose: () => void;
}

export function ForwardModal({
    open,
    title,
    list,
    targetChatID,
    messageCount,
    submitting,
    error,
    onSelectChat,
    onSubmit,
    onClose,
}: ForwardModalProps) {
    const sortedChats = list.status === 'ready'
        ? [...list.chats].sort((a, b) =>
            new Date(b.last_message_at).getTime() - new Date(a.last_message_at).getTime())
        : [];

    return (
        <div
            id="forward-modal"
            className="modal-backdrop"
            style={{ display: open ? 'flex' : 'none' }}
            onClick={(event) => {
                if (event.target === event.currentTarget) {
                    onClose();
                }
            }}
        >
            <div className="modal-window forward-modal-window">
                <h3 id="forward-modal-title">{title}</h3>
                <div id="forward-chat-list" className="forward-chat-list">
                    {(list.status === 'idle' || list.status === 'loading') && (
                        <div className="forward-empty">Загрузка чатов...</div>
                    )}
                    {list.status === 'error' && (
                        <div className="forward-empty">Не удалось загрузить чаты.</div>
                    )}
                    {list.status === 'ready' && sortedChats.length === 0 && (
                        <div className="forward-empty">У вас пока нет чатов.</div>
                    )}
                    {list.status === 'ready' && sortedChats.map(chat => {
                        const chatID = String(chat.id);
                        const name = chat.name || 'Без названия';
                        const typeLabel = chat.is_group ? 'Групповой чат' : 'Личный чат';
                        const dateLabel = chat.last_message_at
                            ? new Date(chat.last_message_at).toLocaleString()
                            : '';
                        const meta = dateLabel ? `${typeLabel} · ${dateLabel}` : typeLabel;
                        return (
                            <div
                                key={chatID}
                                className={`forward-chat-item${targetChatID === chatID ? ' selected' : ''}`}
                                data-chat-id={chatID}
                                onClick={() => onSelectChat(chatID)}
                            >
                                <div className="forward-chat-name">{name}</div>
                                <div className="forward-chat-meta">{meta}</div>
                            </div>
                        );
                    })}
                </div>
                <div
                    id="forward-error"
                    className="forward-error"
                    style={{ display: error ? 'block' : 'none' }}
                >
                    {error}
                </div>
                <div className="modal-actions">
                    <button type="button" id="forward-cancel-btn" onClick={onClose}>
                        Отмена
                    </button>
                    <button
                        type="button"
                        id="forward-submit-btn"
                        disabled={submitting || !targetChatID || messageCount === 0}
                        onClick={onSubmit}
                    >
                        {submitting ? 'Пересылка...' : 'Переслать'}
                    </button>
                </div>
            </div>
        </div>
    );
}

const ROLE_RANK: Record<string, number> = {
    common: 0,
    admin: 1,
    owner: 2,
};

const ROLE_LABELS: Record<string, string> = {
    common: 'Участник',
    admin: 'Админ',
    owner: 'Владелец',
};

function memberDisplayName(member: ChatUser): string {
    return member.nickname || member.user_name || String(member.id);
}

interface GroupInfoModalProps {
    open: boolean;
    chat: Chat | null;
    members: ChatUser[];
    membersLoadedForChat: boolean;
    loading: boolean;
    loadFailed: boolean;
    status: { text: string; kind: string };
    currentUserID: string | null;
    onClose: () => void;
    onKick: (member: ChatUser) => void;
}

export function GroupInfoModal({
    open,
    chat,
    members,
    membersLoadedForChat,
    loading,
    loadFailed,
    status,
    currentUserID,
    onClose,
    onKick,
}: GroupInfoModalProps) {
    const label = ((chat && chat.name) || 'Группа').trim() || 'Группа';
    const title = chat ? (chat.name || 'О группе') : 'О группе';

    const me = members.find(member => String(member.id) === String(currentUserID));
    const membersReady = membersLoadedForChat && !loading && !loadFailed;
    const canManage = Boolean(
        membersReady
        && me
        && (me.role === 'owner' || me.role === 'admin'),
    );

    const sortedMembers = [...members].sort((left, right) => {
        const rankDiff = (ROLE_RANK[right.role] || 0) - (ROLE_RANK[left.role] || 0);
        if (rankDiff !== 0) {
            return rankDiff;
        }
        return memberDisplayName(left).localeCompare(memberDisplayName(right), 'ru');
    });

    const canKick = (member: ChatUser): boolean => {
        if (!me || String(member.id) === String(currentUserID)) {
            return false;
        }
        const myRank = ROLE_RANK[me.role] ?? -1;
        const memberRank = ROLE_RANK[member.role] ?? -1;
        return myRank > memberRank;
    };

    let countText = '';
    if (membersReady) {
        countText = `(${sortedMembers.length})`;
    }

    return (
        <div
            id="group-info-modal"
            className={`modal-backdrop${open ? ' active' : ''}`}
            aria-hidden={!open}
            onClick={(event) => {
                if (event.target === event.currentTarget) {
                    onClose();
                }
            }}
        >
            <div
                className="modal-window group-info-window"
                role="dialog"
                aria-modal="true"
                aria-labelledby="group-info-title"
            >
                <div className="group-info-header">
                    <h3 id="group-info-title">{title}</h3>
                    <button
                        type="button"
                        id="group-info-close"
                        className="icon-btn"
                        title="Закрыть"
                        onClick={onClose}
                    >
                        ×
                    </button>
                </div>

                <div className="group-info-photo-row">
                    <div
                        id="group-photo-preview"
                        className="group-photo-preview"
                        aria-hidden="true"
                        style={{ backgroundColor: groupColor(label) }}
                    >
                        {firstLetter(label)}
                    </div>
                    <div className="group-info-photo-actions">
                        <button
                            type="button"
                            id="group-photo-change-btn"
                            className="secondary-btn"
                            hidden={!canManage}
                            disabled
                            title="Функционал в разработке"
                        >
                            Изменить фото
                        </button>
                        <p className="group-info-hint">
                            Фотографии групповых чатов пока не поддерживаются — здесь оставлена заглушка.
                        </p>
                    </div>
                </div>

                <div className="group-members-header">
                    <h4>Участники <span id="group-members-count">{countText}</span></h4>
                </div>
                <div id="group-members-list" className="group-members-list">
                    {loading || (!membersLoadedForChat && !loadFailed) ? (
                        <div className="group-members-empty">Загрузка участников…</div>
                    ) : loadFailed ? (
                        <div className="group-members-empty">Не удалось загрузить участников.</div>
                    ) : sortedMembers.length === 0 ? (
                        <div className="group-members-empty">В группе пока нет участников.</div>
                    ) : (
                        sortedMembers.map(member => {
                            const userName = memberDisplayName(member);
                            const isSelf = String(member.id) === String(currentUserID);
                            return (
                                <div key={String(member.id)} className="group-member">
                                    <Avatar
                                        userID={member.id}
                                        label={userName}
                                        className="sender-avatar"
                                        variant="chat"
                                    />
                                    <div className="group-member-info">
                                        <strong title={userName}>
                                            {userName}{isSelf ? ' (вы)' : ''}
                                        </strong>
                                        <span className="group-member-role">
                                            {ROLE_LABELS[member.role] || member.role}
                                        </span>
                                    </div>
                                    {canKick(member) && (
                                        <button
                                            type="button"
                                            className="group-member-kick"
                                            title={`Исключить ${userName} из группы`}
                                            onClick={() => onKick(member)}
                                        >
                                            Исключить
                                        </button>
                                    )}
                                </div>
                            );
                        })
                    )}
                </div>
                <div
                    id="group-info-status"
                    className={`group-info-status${status.kind ? ` ${status.kind}` : ''}`}
                    role="status"
                >
                    {status.text}
                </div>

                <div className="modal-actions">
                    <button type="button" id="group-info-close-btn" onClick={onClose}>
                        Закрыть
                    </button>
                </div>
            </div>
        </div>
    );
}
