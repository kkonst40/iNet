import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { DragEvent, KeyboardEvent as ReactKeyboardEvent, MouseEvent as ReactMouseEvent } from 'react';
import { SiteNav } from '../../components/SiteNav';
import { Avatar } from '../../components/Avatar';
import { apiFetch, getAccessToken, getUserID, openWebSocket } from '../../lib/auth';
import type { AuthError } from '../../lib/auth';
import { apiRequest, forwardMessage } from '../../lib/chatApi';
import type { ChatUsersResponse, ChatsResponse, MessagesResponse } from '../../lib/chatApi';
import {
    firstLetter,
    groupColor,
} from '../../lib/format';
import { useBodyClass, useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import type {
    Chat,
    ChatAttachment,
    ChatMessage,
    ChatUser,
    HistoryMessage,
    ReplyTarget,
    UploadedAsset,
    WsEvent,
    WsEventPayload,
} from '../../lib/types';
import chatCss from '../../styles/chat.css?inline';
import navCss from '../../styles/nav.css?inline';
import { ChatLightbox } from './ChatLightbox';
import { CreateChatModals, ForwardModal, GroupInfoModal } from './ChatModals';
import type { ForwardListState } from './ChatModals';
import { MessageItem } from './MessageItem';
import {
    IMAGE_TYPES,
    MAX_ATTACHMENT_BYTES,
    MAX_ATTACHMENTS,
    MediaBlobCache,
    deleteUploadedMedia,
    fileExtension,
    uploadAttachmentFile,
} from './media';

const STYLES = [chatCss, navCss];

const MESSAGE_MAX_CHARS = 4096;
const MESSAGE_PAGE_SIZE = 50;
const SELECTED_CHAT_STORAGE_KEY = 'ichat.chat.selectedChatId';

const chatTimeFormatter = new Intl.DateTimeFormat('ru-RU', {
    hour: '2-digit',
    minute: '2-digit',
});

const chatDateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
});

const chatFullDateFormatter = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
});

const ROLE_RANK: Record<string, number> = {
    common: 0,
    admin: 1,
    owner: 2,
};

type ChatFilter = 'all' | 'personal' | 'group';

type MessagesPlaceholder =
    | { kind: 'initial' }
    | { kind: 'compact'; text: string }
    | { kind: 'empty'; title: string; text: string };

interface PendingAttachment {
    key: number;
    file: File;
    kind: 'image' | 'document';
    fileName: string;
    previewURL: string;
    status: 'uploading' | 'ready' | 'error';
    id?: string;
    width?: number;
    height?: number;
    error?: string;
}

interface ContextMessage {
    id: string;
    userId: string;
    userName: string;
    text: string;
    attachmentCount: number;
    isOwn: boolean;
    canDelete: boolean;
    isForwarded: boolean;
}

interface ContextMenuState {
    message: ContextMessage;
    clientX: number;
    clientY: number;
    left?: number;
    top?: number;
}

interface LightboxState {
    items: ChatAttachment[];
    index: number;
}

function formatChatTime(value: string): string {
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

function chatDisplayName(chat: Chat): string {
    return chat.name || (chat.is_group ? 'Группа' : 'Личный чат');
}

function memberDisplayName(member: ChatUser): string {
    return member.nickname || member.user_name || String(member.id);
}

function splitMessageText(text: string): string[] {
    const chars = Array.from(text);
    if (chars.length <= MESSAGE_MAX_CHARS) {
        return [text];
    }

    const chunks: string[] = [];
    for (let i = 0; i < chars.length; i += MESSAGE_MAX_CHARS) {
        chunks.push(chars.slice(i, i + MESSAGE_MAX_CHARS).join(''));
    }
    return chunks;
}

function convertHistoryMessage(msg: HistoryMessage): ChatMessage {
    return {
        msgId: String(msg.id),
        userId: msg.user_id,
        userName: msg.user_name,
        text: msg.text,
        attachments: msg.attachments || [],
        replyTo: msg.reply_to
            ? {
                msgId: String(msg.reply_to.id),
                userId: msg.reply_to.user_id,
                userName: msg.reply_to.user_name,
                text: msg.reply_to.text,
                attachmentCount: msg.reply_to.attachment_count || 0,
            }
            : null,
        forwardedFrom: msg.forwarded_from
            ? {
                userId: msg.forwarded_from.user_id,
                userName: msg.forwarded_from.user_name,
            }
            : null,
    };
}

function convertIncomingMessage(payload: WsEventPayload): ChatMessage {
    return {
        msgId: String(payload.msg_id),
        userId: payload.user_id,
        userName: payload.user_name,
        text: payload.text || '',
        attachments: payload.attachments || [],
        replyTo: payload.reply_to
            ? {
                msgId: String(payload.reply_to.msg_id),
                userId: payload.reply_to.user_id,
                userName: payload.reply_to.user_name,
                text: payload.reply_to.text,
                attachmentCount: payload.reply_to.attachment_count || 0,
            }
            : null,
        forwardedFrom: payload.forwarded_from
            ? {
                userId: payload.forwarded_from.user_id,
                userName: payload.forwarded_from.user_name,
            }
            : null,
    };
}

async function readGroupError(response: Response): Promise<string> {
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
        const data = JSON.parse(text) as { message?: string };
        return data.message || text;
    } catch {
        return text;
    }
}

export function ChatPage() {
    usePageStyles(STYLES);
    useBodyClass('with-site-nav');

    const [currentUserID, setCurrentUserID] = useState<string | null>(null);
    const currentUserIDRef = useRef<string | null>(null);

    const [allChats, setAllChats] = useState<Chat[]>([]);
    const allChatsRef = useRef<Chat[]>([]);
    const [chatsLoaded, setChatsLoaded] = useState(false);
    const [currentChatFilter, setCurrentChatFilterState] = useState<ChatFilter>('all');
    const currentChatFilterRef = useRef<ChatFilter>('all');
    const [currentChatId, setCurrentChatIdState] = useState<string | null>(null);
    const currentChatIdRef = useRef<string | null>(null);

    const [headingChat, setHeadingChat] = useState<Chat | null>(null);
    const headingChatRef = useRef<Chat | null>(null);
    const [pageTitle, setPageTitle] = useState('Чаты — iNet');
    const [messagesGroupChat, setMessagesGroupChat] = useState(false);

    const [messages, setMessages] = useState<ChatMessage[]>([]);
    const messagesRef = useRef<ChatMessage[]>([]);
    const [placeholder, setPlaceholderState] = useState<MessagesPlaceholder | null>({ kind: 'initial' });
    const placeholderRef = useRef<MessagesPlaceholder | null>({ kind: 'initial' });
    const oldestMessageIDRef = useRef<string | null>(null);
    const hasMoreMessagesRef = useRef(false);
    const loadingOlderRef = useRef(false);
    const messageRequestIDRef = useRef(0);
    const pendingScrollRef = useRef<'bottom' | null>(null);
    const scrollAdjustRef = useRef<{ prevHeight: number; prevTop: number } | null>(null);

    const [editingMessageId, setEditingMessageId] = useState<string | null>(null);
    const editingMessageIdRef = useRef<string | null>(null);
    const [draft, setDraftState] = useState('');
    const draftRef = useRef('');
    const [replyToMessage, setReplyToMessageState] = useState<ReplyTarget | null>(null);
    const replyToMessageRef = useRef<ReplyTarget | null>(null);
    const sendingRef = useRef(false);

    const [selectionMode, setSelectionMode] = useState(false);
    const selectionModeRef = useRef(false);
    const [selectedMessageIDs, setSelectedMessageIDs] = useState<Set<string>>(new Set());
    const selectedMessageIDsRef = useRef<Set<string>>(new Set());
    const [highlightId, setHighlightId] = useState<string | null>(null);
    const highlightTimerRef = useRef<number | null>(null);

    const [pendingAttachments, setPendingAttachments] = useState<PendingAttachment[]>([]);
    const pendingAttachmentsRef = useRef<PendingAttachment[]>([]);
    const pendingSeqRef = useRef(0);
    const [attachmentStatus, setAttachmentStatusState] = useState<{ text: string; kind: string }>({
        text: '',
        kind: '',
    });
    const [inputDragOver, setInputDragOver] = useState(false);
    const attachInputRef = useRef<HTMLInputElement>(null);
    const msgInputRef = useRef<HTMLTextAreaElement>(null);
    const messagesDivRef = useRef<HTMLDivElement>(null);

    const [contextMenu, setContextMenu] = useState<ContextMenuState | null>(null);
    const contextMenuRef = useRef<HTMLDivElement>(null);

    const [lightbox, setLightbox] = useState<LightboxState | null>(null);
    const mediaCacheRef = useRef<MediaBlobCache | null>(null);
    if (!mediaCacheRef.current) {
        mediaCacheRef.current = new MediaBlobCache();
    }
    const mediaCache = mediaCacheRef.current;

    const [forwardOpen, setForwardOpen] = useState(false);
    const forwardOpenRef = useRef(false);
    const [forwardTitle, setForwardTitle] = useState('Переслать сообщение');
    const [forwardMessageIDs, setForwardMessageIDs] = useState<string[]>([]);
    const forwardMessageIDsRef = useRef<string[]>([]);
    const [forwardTargetChatID, setForwardTargetChatID] = useState<string | null>(null);
    const forwardTargetChatIDRef = useRef<string | null>(null);
    const forwardInProgressRef = useRef(false);
    const [forwardSubmitting, setForwardSubmitting] = useState(false);
    const [forwardList, setForwardList] = useState<ForwardListState>({ status: 'idle', chats: [] });
    const [forwardError, setForwardError] = useState('');
    const forwardChatsRequestIDRef = useRef(0);

    const [newChatMenuOpen, setNewChatMenuOpen] = useState(false);
    const newChatMenuRef = useRef<HTMLDivElement>(null);
    const [personalOpen, setPersonalOpen] = useState(false);
    const [personalValue, setPersonalValue] = useState('');
    const [groupOpen, setGroupOpen] = useState(false);
    const [groupName, setGroupName] = useState('');
    const [groupUsers, setGroupUsers] = useState('');
    const isCreatingChatRef = useRef(false);

    const [groupMembers, setGroupMembers] = useState<ChatUser[]>([]);
    const groupMembersRef = useRef<ChatUser[]>([]);
    const [groupMembersChatID, setGroupMembersChatID] = useState<string | null>(null);
    const groupMembersChatIDRef = useRef<string | null>(null);
    const [groupMembersLoaded, setGroupMembersLoaded] = useState(false);
    const groupMembersLoadedRef = useRef(false);
    const groupMembersPromiseRef = useRef<Promise<ChatUser[]> | null>(null);
    const groupMembersRequestIDRef = useRef(0);
    const [groupModalOpen, setGroupModalOpen] = useState(false);
    const groupModalOpenRef = useRef(false);
    const [groupLoading, setGroupLoading] = useState(false);
    const [groupLoadFailed, setGroupLoadFailed] = useState(false);
    const [groupStatus, setGroupStatus] = useState<{ text: string; kind: string }>({
        text: '',
        kind: '',
    });
    const groupActionLoadingRef = useRef(false);

    const mountedRef = useRef(true);
    const socketRef = useRef<WebSocket | null>(null);
    const reconnectTimerRef = useRef<number | null>(null);

    const groupChat = headingChat && headingChat.is_group ? headingChat : null;
    const groupChatRef = useRef<Chat | null>(null);
    groupChatRef.current = groupChat;

    useDocumentTitle(pageTitle);

    const updateDraft = (value: string) => {
        draftRef.current = value;
        setDraftState(value);
    };

    const updateReply = (value: ReplyTarget | null) => {
        replyToMessageRef.current = value;
        setReplyToMessageState(value);
    };

    const commitMessages = (next: ChatMessage[]) => {
        messagesRef.current = next;
        setMessages(next);
    };

    const setPlaceholder = (next: MessagesPlaceholder | null) => {
        placeholderRef.current = next;
        setPlaceholderState(next);
    };

    const commitChats = (next: Chat[]) => {
        allChatsRef.current = next;
        setAllChats(next);
    };

    const setCurrentChatId = (next: string | null) => {
        currentChatIdRef.current = next;
        setCurrentChatIdState(next);
    };

    const commitPending = (next: PendingAttachment[]) => {
        pendingAttachmentsRef.current = next;
        setPendingAttachments(next);
    };

    const setAttachmentStatus = (text: string, kind = '') => {
        setAttachmentStatusState({ text, kind });
    };

    const showAttachmentStatus = (text: string, kind = 'error') => {
        setAttachmentStatus(text, kind);
    };

    const updateChatHeading = (chat: Chat | null) => {
        headingChatRef.current = chat;
        setHeadingChat(chat);
        if (!chat) {
            setPageTitle('iNet');
            return;
        }
        const name = chatDisplayName(chat);
        setPageTitle(`${name} — iNet`);
    };

    const updateSelection = (mode: boolean, nextSet: Set<string>) => {
        selectionModeRef.current = mode;
        setSelectionMode(mode);
        selectedMessageIDsRef.current = nextSet;
        setSelectedMessageIDs(nextSet);
    };

    const enterSelectionMode = (messageID?: string | null) => {
        const next = new Set(selectedMessageIDsRef.current);
        if (messageID) {
            next.add(String(messageID));
        }
        updateSelection(true, next);
    };

    const exitSelectionMode = () => {
        updateSelection(false, new Set());
    };

    const toggleMessageSelection = (messageID: string) => {
        const id = String(messageID);
        const next = new Set(selectedMessageIDsRef.current);
        if (next.has(id)) {
            next.delete(id);
        } else {
            next.add(id);
        }
        updateSelection(selectionModeRef.current, next);
    };

    const removeFromSelection = (messageID: string) => {
        const next = new Set(selectedMessageIDsRef.current);
        if (next.delete(String(messageID))) {
            updateSelection(selectionModeRef.current, next);
        }
    };

    const hideMessageContextMenu = () => {
        setContextMenu(null);
    };

    const clearReply = () => {
        updateReply(null);
    };

    const exitEditMode = () => {
        editingMessageIdRef.current = null;
        setEditingMessageId(null);
        updateDraft('');
    };

    const clearPendingAttachments = (deleteUploads = true) => {
        const items = pendingAttachmentsRef.current;
        for (const item of items) {
            if (item.previewURL) {
                URL.revokeObjectURL(item.previewURL);
            }
            if (deleteUploads && item.id) {
                deleteUploadedMedia(item.id).catch(error => {
                    console.warn('delete pending attachment failed', error);
                });
            }
        }
        commitPending([]);
        setAttachmentStatus('', '');
    };

    const updatePendingItem = (
        key: number,
        updater: (item: PendingAttachment) => PendingAttachment,
    ) => {
        commitPending(pendingAttachmentsRef.current.map(item => (
            item.key === key ? updater(item) : item
        )));
    };

    const uploadAttachment = async (item: PendingAttachment) => {
        try {
            const asset: UploadedAsset = await uploadAttachmentFile(item.file);
            if (!pendingAttachmentsRef.current.some(candidate => candidate.key === item.key)) {
                if (asset && asset.id) {
                    deleteUploadedMedia(asset.id).catch(error => {
                        console.warn('delete removed attachment failed', error);
                    });
                }
                return;
            }

            updatePendingItem(item.key, current => ({
                ...current,
                id: asset.id,
                kind: asset.kind === 'document' ? 'document' : asset.kind === 'image' ? 'image' : current.kind,
                fileName: asset.file_name || current.fileName,
                width: asset.width,
                height: asset.height,
                status: 'ready',
            }));
        } catch (error) {
            if (!pendingAttachmentsRef.current.some(candidate => candidate.key === item.key)) {
                return;
            }

            const message = error instanceof Error && error.message
                ? error.message
                : 'Не удалось загрузить файл.';
            updatePendingItem(item.key, current => ({
                ...current,
                status: 'error',
                error: message,
            }));
            setAttachmentStatus(message, 'error');
        }
    };

    const addAttachmentFiles = (fileList: FileList | File[] | null) => {
        if (editingMessageIdRef.current !== null || !currentChatIdRef.current) {
            return;
        }

        const files = Array.from(fileList || []);
        if (files.length === 0) {
            return;
        }

        const freeSlots = MAX_ATTACHMENTS - pendingAttachmentsRef.current.length;
        if (freeSlots <= 0) {
            setAttachmentStatus(`Можно прикрепить не более ${MAX_ATTACHMENTS} файлов.`, 'error');
            return;
        }

        let accepted = 0;
        for (const file of files) {
            if (accepted >= freeSlots) {
                setAttachmentStatus(`Можно прикрепить не более ${MAX_ATTACHMENTS} файлов.`, 'error');
                break;
            }
            if (file.size === 0) {
                setAttachmentStatus(`Файл «${file.name || 'без имени'}» пустой.`, 'error');
                continue;
            }
            if (file.size > MAX_ATTACHMENT_BYTES) {
                setAttachmentStatus(`Файл «${file.name || 'без имени'}» больше 10 МБ.`, 'error');
                continue;
            }

            const isImage = IMAGE_TYPES.has(file.type);
            const item: PendingAttachment = {
                key: ++pendingSeqRef.current,
                file,
                kind: isImage ? 'image' : 'document',
                fileName: file.name || 'file',
                previewURL: isImage ? URL.createObjectURL(file) : '',
                status: 'uploading',
            };
            commitPending([...pendingAttachmentsRef.current, item]);
            accepted++;
            void uploadAttachment(item);
        }

        if (accepted > 0) {
            setAttachmentStatus('', '');
        }
    };

    const removeAttachment = (item: PendingAttachment) => {
        if (item.previewURL) {
            URL.revokeObjectURL(item.previewURL);
        }
        if (item.id) {
            deleteUploadedMedia(item.id).catch(error => {
                console.warn('delete attachment failed', error);
            });
        }

        commitPending(pendingAttachmentsRef.current.filter(candidate => candidate.key !== item.key));
        if (!pendingAttachmentsRef.current.some(candidate => candidate.status === 'error')) {
            setAttachmentStatus('', '');
        }
    };

    const getReadyAttachmentIDs = () => pendingAttachmentsRef.current
        .filter(item => item.status === 'ready' && item.id)
        .map(item => item.id as string);

    const startReply = (message: ContextMessage) => {
        if (editingMessageIdRef.current !== null) {
            exitEditMode();
        }

        updateReply({
            msgId: message.id,
            userId: message.userId || null,
            userName: message.userName,
            text: message.text,
            attachmentCount: message.attachmentCount || 0,
        });

        window.requestAnimationFrame(() => msgInputRef.current?.focus());
    };

    const enterEditMode = (msgId: string, currentText: string) => {
        clearReply();
        clearPendingAttachments(true);
        editingMessageIdRef.current = msgId;
        setEditingMessageId(msgId);
        updateDraft(currentText);
        window.requestAnimationFrame(() => msgInputRef.current?.focus());
    };

    const resetGroupMembersCache = () => {
        groupMembersRequestIDRef.current += 1;
        groupMembersRef.current = [];
        setGroupMembers([]);
        groupMembersChatIDRef.current = null;
        setGroupMembersChatID(null);
        groupMembersLoadedRef.current = false;
        setGroupMembersLoaded(false);
        groupMembersPromiseRef.current = null;
    };

    const applyMembers = (chatID: string, list: ChatUser[]) => {
        if (!groupChatRef.current || String(groupChatRef.current.id) !== String(chatID)) {
            return;
        }
        groupMembersRef.current = list;
        setGroupMembers(list);
        groupMembersChatIDRef.current = String(chatID);
        setGroupMembersChatID(String(chatID));
        groupMembersLoadedRef.current = true;
        setGroupMembersLoaded(true);
    };

    const fetchMembers = async (chatID: string): Promise<ChatUser[]> => {
        const response = await apiFetch(`/api/chat/chatusers/${chatID}`);
        if (!response.ok) {
            throw new Error(await readGroupError(response));
        }
        const data = await response.json() as ChatUsersResponse;
        return Array.isArray(data.users) ? data.users : [];
    };

    const loadMembersFromServer = (chatID: string): Promise<ChatUser[]> => {
        resetGroupMembersCache();
        const normalizedChatID = String(chatID);
        groupMembersChatIDRef.current = normalizedChatID;
        const requestID = groupMembersRequestIDRef.current;

        const promise = fetchMembers(chatID)
            .then(list => {
                if (requestID !== groupMembersRequestIDRef.current) {
                    return list;
                }
                applyMembers(chatID, list);
                return list;
            })
            .finally(() => {
                if (requestID === groupMembersRequestIDRef.current) {
                    groupMembersPromiseRef.current = null;
                }
            });

        groupMembersPromiseRef.current = promise;
        return promise;
    };

    const preloadMembers = (chatID: string): Promise<ChatUser[]> => {
        const normalizedChatID = String(chatID);
        if (groupMembersChatIDRef.current === normalizedChatID
            && groupMembersRef.current.length > 0) {
            return Promise.resolve(groupMembersRef.current);
        }
        if (groupMembersPromiseRef.current && groupMembersChatIDRef.current === normalizedChatID) {
            return groupMembersPromiseRef.current;
        }
        return loadMembersFromServer(chatID);
    };

    const closeGroupInfoModal = () => {
        groupModalOpenRef.current = false;
        setGroupModalOpen(false);
        document.body.style.overflow = '';
        setGroupStatus({ text: '', kind: '' });
        setGroupLoading(false);
        groupActionLoadingRef.current = false;
    };

    const openGroupInfo = async () => {
        const chat = groupChatRef.current;
        if (!chat) {
            return;
        }

        groupModalOpenRef.current = true;
        setGroupModalOpen(true);
        document.body.style.overflow = 'hidden';
        setGroupStatus({ text: '', kind: '' });
        setGroupLoadFailed(false);
        setGroupLoading(true);

        const chatID = String(chat.id);
        try {
            await preloadMembers(chatID);
            if (!groupModalOpenRef.current || !groupChatRef.current
                || String(groupChatRef.current.id) !== chatID) {
                return;
            }
            setGroupLoading(false);
        } catch (error) {
            console.warn('load group members failed', error);
            if (!groupModalOpenRef.current || !groupChatRef.current
                || String(groupChatRef.current.id) !== chatID) {
                return;
            }
            setGroupLoading(false);
            setGroupLoadFailed(true);
            setGroupStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Ошибка загрузки участников.',
                kind: 'error',
            });
        }
    };

    const kickMember = async (member: ChatUser) => {
        const chat = groupChatRef.current;
        if (!chat || groupActionLoadingRef.current) {
            return;
        }

        const userName = memberDisplayName(member);
        if (!window.confirm(`Исключить ${userName} из группы?`)) {
            return;
        }

        groupActionLoadingRef.current = true;
        setGroupStatus({ text: `Исключение ${userName}…`, kind: 'pending' });
        let membersReset = false;

        try {
            const response = await apiFetch(
                `/api/chat/chatusers/${chat.id}/${member.id}`,
                { method: 'DELETE' },
            );
            if (!response.ok) {
                throw new Error(await readGroupError(response));
            }

            resetGroupMembersCache();
            membersReset = true;
            setGroupLoading(true);
            setGroupLoadFailed(false);
            await preloadMembers(chat.id);

            if (!groupModalOpenRef.current || !groupChatRef.current
                || String(groupChatRef.current.id) !== String(chat.id)) {
                return;
            }
            setGroupLoading(false);
            setGroupStatus({ text: `${userName} исключён из группы.`, kind: 'success' });
        } catch (error) {
            console.warn('kick group member failed', error);
            if (groupModalOpenRef.current) {
                setGroupLoading(false);
                if (membersReset) {
                    setGroupLoadFailed(true);
                }
                setGroupStatus({
                    text: error instanceof Error && error.message
                        ? error.message
                        : 'Не удалось исключить участника.',
                    kind: 'error',
                });
            }
        } finally {
            groupActionLoadingRef.current = false;
        }
    };

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                setNewChatMenuOpen(false);
                setPersonalOpen(false);
                setGroupOpen(false);
            }
        };
        document.addEventListener('keydown', onKeyDown);
        return () => document.removeEventListener('keydown', onKeyDown);
    }, []);

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape' && groupModalOpenRef.current) {
                closeGroupInfoModal();
            }
        };
        document.addEventListener('keydown', onKeyDown);
        return () => document.removeEventListener('keydown', onKeyDown);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    useEffect(() => {
        const onDocumentClick = (event: MouseEvent) => {
            const target = event.target;
            if (!(target instanceof Element) || !newChatMenuRef.current?.contains(target)) {
                setNewChatMenuOpen(false);
            }
        };
        document.addEventListener('click', onDocumentClick);
        return () => document.removeEventListener('click', onDocumentClick);
    }, []);

    useEffect(() => {
        const onDocumentClick = () => hideMessageContextMenu();
        const onDocumentContextMenu = (event: MouseEvent) => {
            if (!(event.target instanceof Element) || !event.target.closest('.message')) {
                hideMessageContextMenu();
            }
        };
        const onScroll = () => hideMessageContextMenu();
        const onResize = () => hideMessageContextMenu();

        document.addEventListener('click', onDocumentClick);
        document.addEventListener('contextmenu', onDocumentContextMenu);
        document.addEventListener('scroll', onScroll, true);
        window.addEventListener('resize', onResize);
        return () => {
            document.removeEventListener('click', onDocumentClick);
            document.removeEventListener('contextmenu', onDocumentContextMenu);
            document.removeEventListener('scroll', onScroll, true);
            window.removeEventListener('resize', onResize);
        };
    }, []);

    useLayoutEffect(() => {
        if (!contextMenu) {
            return;
        }
        const menu = contextMenuRef.current;
        if (!menu) {
            return;
        }
        if (contextMenu.left !== undefined && contextMenu.top !== undefined) {
            return;
        }

        const rect = menu.getBoundingClientRect();
        const left = Math.min(contextMenu.clientX, window.innerWidth - rect.width - 8);
        const top = Math.min(contextMenu.clientY, window.innerHeight - rect.height - 8);
        setContextMenu({
            ...contextMenu,
            left: Math.max(8, left),
            top: Math.max(8, top),
        });
    }, [contextMenu]);

    useLayoutEffect(() => {
        const input = msgInputRef.current;
        if (!input) {
            return;
        }
        input.style.height = 'auto';
        input.style.height = `${Math.min(input.scrollHeight, 120)}px`;
    }, [draft, currentChatId]);

    useLayoutEffect(() => {
        const div = messagesDivRef.current;
        if (!div) {
            return;
        }

        const adjust = scrollAdjustRef.current;
        if (adjust) {
            scrollAdjustRef.current = null;
            div.scrollTop = adjust.prevTop + (div.scrollHeight - adjust.prevHeight);
            return;
        }

        if (pendingScrollRef.current === 'bottom') {
            pendingScrollRef.current = null;
            div.scrollTop = div.scrollHeight;
            window.requestAnimationFrame(() => maybeLoadOlderMessagesRef.current());
        }
    }, [messages, placeholder, currentChatId]);

    const updateMessageText = (msgId: string, text: string) => {
        if (!messagesRef.current.some(message => String(message.msgId) === String(msgId))) {
            return;
        }
        commitMessages(messagesRef.current.map(message => (
            String(message.msgId) === String(msgId) ? { ...message, text } : message
        )));
    };

    const removeMessageElement = (msgId: string) => {
        if (!messagesRef.current.some(message => String(message.msgId) === String(msgId))) {
            return;
        }
        commitMessages(messagesRef.current.filter(message => String(message.msgId) !== String(msgId)));
    };

    const appendIncomingMessage = (payload: WsEventPayload) => {
        const message = convertIncomingMessage(payload);
        commitMessages([...messagesRef.current, message]);
        setPlaceholder(null);

        if (currentUserIDRef.current && payload.user_id
            && String(payload.user_id) === String(currentUserIDRef.current)) {
            pendingScrollRef.current = 'bottom';
            const div = messagesDivRef.current;
            if (div) {
                div.scrollTop = div.scrollHeight;
            }
        }
    };

    const focusMessage = (messageId: string) => {
        const target = document.getElementById(`msg-${messageId}`);
        if (!target) {
            return;
        }
        target.scrollIntoView({ behavior: 'smooth', block: 'center' });
        setHighlightId(messageId);
        if (highlightTimerRef.current) {
            window.clearTimeout(highlightTimerRef.current);
        }
        highlightTimerRef.current = window.setTimeout(() => {
            setHighlightId(null);
            highlightTimerRef.current = null;
        }, 1200);
    };

    const loadOlderMessagesRef = useRef<() => Promise<void>>(async () => {});
    const maybeLoadOlderMessagesRef = useRef<() => void>(() => {});

    const loadOlderMessages = async (): Promise<void> => {
        const chatID = currentChatIdRef.current;
        const cursor = oldestMessageIDRef.current;
        if (!chatID || !cursor || !hasMoreMessagesRef.current || loadingOlderRef.current) {
            return;
        }

        const requestID = messageRequestIDRef.current;
        loadingOlderRef.current = true;
        let loaded = false;

        try {
            const data = await apiRequest<MessagesResponse>(
                `/api/chat/chats/${chatID}/messages?from=${encodeURIComponent(cursor)}&count=${MESSAGE_PAGE_SIZE}`,
            );

            if (currentChatIdRef.current !== chatID || messageRequestIDRef.current !== requestID) {
                return;
            }
            if (!data || !Array.isArray(data.messages)) {
                return;
            }

            loaded = true;
            if (data.messages.length === 0) {
                hasMoreMessagesRef.current = false;
                return;
            }

            const older = data.messages.slice().reverse().map(convertHistoryMessage);
            const div = messagesDivRef.current;
            if (div) {
                scrollAdjustRef.current = {
                    prevHeight: div.scrollHeight,
                    prevTop: div.scrollTop,
                };
            }
            oldestMessageIDRef.current = String(data.messages[data.messages.length - 1].id);
            hasMoreMessagesRef.current = data.messages.length === MESSAGE_PAGE_SIZE;
            commitMessages([...older, ...messagesRef.current]);
        } catch (error) {
            console.warn('load older messages failed', error);
        } finally {
            if (currentChatIdRef.current === chatID && messageRequestIDRef.current === requestID) {
                loadingOlderRef.current = false;
                if (loaded) {
                    window.requestAnimationFrame(() => maybeLoadOlderMessagesRef.current());
                }
            }
        }
    };

    loadOlderMessagesRef.current = loadOlderMessages;

    const maybeLoadOlderMessages = () => {
        const div = messagesDivRef.current;
        if (hasMoreMessagesRef.current && div && div.scrollHeight <= div.clientHeight) {
            void loadOlderMessagesRef.current();
        }
    };
    maybeLoadOlderMessagesRef.current = maybeLoadOlderMessages;

    const handleDeleteMessage = async (messageId: string) => {
        const result = await apiRequest(`/api/chat/messages/${messageId}`, 'DELETE');
        if (result === null) {
            throw new Error('delete message failed');
        }
    };

    const canDeleteOtherMessage = (userId: string): boolean => {
        const chat = groupChatRef.current;
        if (!chat || !currentUserIDRef.current || !userId) {
            return false;
        }
        if (groupMembersChatIDRef.current !== String(chat.id) || !groupMembersLoadedRef.current) {
            return false;
        }

        const members = groupMembersRef.current;
        const member = members.find(item => String(item.id) === String(userId));
        const me = members.find(item => String(item.id) === String(currentUserIDRef.current));
        if (!member || !me) {
            return false;
        }

        const myRank = ROLE_RANK[me.role] ?? -1;
        const memberRank = ROLE_RANK[member.role] ?? -1;
        return myRank > memberRank;
    };

    const openContextMenu = (clientX: number, clientY: number, messageElement: HTMLElement) => {
        const messageID = messageElement.dataset.messageId;
        if (!messageID) {
            return;
        }
        const message = messagesRef.current.find(item => String(item.msgId) === String(messageID));
        if (!message) {
            return;
        }

        const userId = message.userId == null ? '' : String(message.userId);
        const isOwn = Boolean(
            currentUserIDRef.current
            && userId
            && userId === String(currentUserIDRef.current),
        );
        const attachmentCount = Array.isArray(message.attachments) ? message.attachments.length : 0;

        setContextMenu({
            message: {
                id: String(message.msgId),
                userId,
                userName: message.userName || '',
                text: message.text,
                attachmentCount,
                isOwn,
                canDelete: isOwn || canDeleteOtherMessage(userId),
                isForwarded: Boolean(message.forwardedFrom),
            },
            clientX,
            clientY,
        });
    };

    const handleMessagesContextMenu = (event: ReactMouseEvent<HTMLDivElement>) => {
        const target = event.target;
        if (!(target instanceof Element)) {
            return;
        }
        const messageElement = target.closest('.message');
        if (!(messageElement instanceof HTMLElement)) {
            return;
        }

        event.preventDefault();
        if (selectionModeRef.current) {
            return;
        }

        openContextMenu(event.clientX, event.clientY, messageElement);
    };

    const handleMessagesClick = (event: ReactMouseEvent<HTMLDivElement>) => {
        const target = event.target;
        if (!(target instanceof Element)) {
            return;
        }
        const messageElement = target.closest('.message');
        if (!(messageElement instanceof HTMLElement)) {
            return;
        }
        const messageID = messageElement.dataset.messageId;
        if (!messageID) {
            return;
        }

        if (selectionModeRef.current) {
            event.preventDefault();
            toggleMessageSelection(messageID);
            return;
        }

        if (event.ctrlKey || event.metaKey) {
            event.preventDefault();
            enterSelectionMode(messageID);
        }
    };

    const openForwardModal = async (messageIDs: string[]) => {
        const ids = [...new Set(messageIDs.map(String))];
        if (ids.length === 0) {
            return;
        }

        forwardMessageIDsRef.current = ids;
        setForwardMessageIDs(ids);
        forwardTargetChatIDRef.current = null;
        setForwardTargetChatID(null);
        forwardInProgressRef.current = false;
        setForwardSubmitting(false);
        setForwardError('');
        setForwardTitle(ids.length === 1 ? 'Переслать сообщение' : `Переслать сообщения (${ids.length})`);
        forwardOpenRef.current = true;
        setForwardOpen(true);

        const requestID = ++forwardChatsRequestIDRef.current;
        setForwardList({ status: 'loading', chats: [] });

        const data = await apiRequest<ChatsResponse>('/api/chat/chats');
        if (requestID !== forwardChatsRequestIDRef.current || !forwardOpenRef.current) {
            return;
        }

        if (!data || !Array.isArray(data.chats)) {
            setForwardList({ status: 'error', chats: [] });
            return;
        }

        setForwardList({ status: 'ready', chats: data.chats });
    };

    const closeForwardModal = () => {
        if (forwardInProgressRef.current) {
            return;
        }

        forwardChatsRequestIDRef.current += 1;
        forwardOpenRef.current = false;
        setForwardOpen(false);
        setForwardList({ status: 'idle', chats: [] });
        forwardMessageIDsRef.current = [];
        setForwardMessageIDs([]);
        forwardTargetChatIDRef.current = null;
        setForwardTargetChatID(null);
        setForwardError('');
    };

    const selectForwardChat = (chatID: string) => {
        if (forwardInProgressRef.current) {
            return;
        }
        forwardTargetChatIDRef.current = String(chatID);
        setForwardTargetChatID(String(chatID));
    };

    const submitForward = async () => {
        const targetChatID = forwardTargetChatIDRef.current;
        const ids = forwardMessageIDsRef.current;
        if (forwardInProgressRef.current || !targetChatID || ids.length === 0) {
            return;
        }

        const total = ids.length;
        forwardInProgressRef.current = true;
        setForwardSubmitting(true);
        setForwardError('');

        let sent = 0;
        try {
            for (; sent < ids.length; sent++) {
                await forwardMessage(targetChatID, ids[sent]);
            }
        } catch (error) {
            console.warn('forward message failed', error);

            const forwardedIDs = ids.slice(0, sent);
            const remaining = ids.slice(sent);
            forwardMessageIDsRef.current = remaining;
            setForwardMessageIDs(remaining);

            if (forwardedIDs.length > 0) {
                const nextSelected = new Set(selectedMessageIDsRef.current);
                forwardedIDs.forEach(id => nextSelected.delete(String(id)));
                updateSelection(selectionModeRef.current, nextSelected);
            }

            forwardInProgressRef.current = false;
            setForwardSubmitting(false);
            setForwardError(
                `Не удалось переслать сообщения (отправлено ${sent} из ${total}). Попробуйте ещё раз.`,
            );
            return;
        }

        forwardInProgressRef.current = false;
        setForwardSubmitting(false);
        closeForwardModal();
        exitSelectionMode();
        void loadChats();
    };

    const selectedIDsInOrder = () => messagesRef.current
        .filter(message => selectedMessageIDsRef.current.has(String(message.msgId)))
        .map(message => String(message.msgId));

    const openForwardModalForSelection = () => {
        const ids = selectedIDsInOrder();
        if (ids.length === 0) {
            return;
        }
        void openForwardModal(ids);
    };

    const handleEditSave = async () => {
        const editingId = editingMessageIdRef.current;
        if (!editingId) {
            return;
        }

        const text = draftRef.current.trim();
        if (Array.from(text).length > MESSAGE_MAX_CHARS) {
            window.alert(`При редактировании сообщение не может быть длиннее ${MESSAGE_MAX_CHARS} символов.`);
            return;
        }

        sendingRef.current = true;
        updateDraft('');

        try {
            const response = await apiFetch(`/api/chat/messages/${editingId}`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ text }),
            });

            if (!response.ok) {
                updateDraft(text);
                window.alert('Не удалось сохранить сообщение.');
                return;
            }

            exitEditMode();
        } catch (error) {
            console.warn('edit message failed', error);
            updateDraft(text);
        } finally {
            sendingRef.current = false;
        }
    };

    const sendNewMessage = async () => {
        const chatId = currentChatIdRef.current;
        if (!chatId) {
            return;
        }

        const text = draftRef.current.trim();
        const attachmentIDs = getReadyAttachmentIDs();
        if (!text && attachmentIDs.length === 0) {
            return;
        }

        if (pendingAttachmentsRef.current.some(item => item.status === 'uploading')) {
            showAttachmentStatus('Дождитесь загрузки файлов.');
            return;
        }
        if (pendingAttachmentsRef.current.some(item => item.status === 'error')) {
            showAttachmentStatus('Удалите файлы с ошибкой, чтобы продолжить.');
            return;
        }

        const reply = replyToMessageRef.current;
        const replyToID = reply ? reply.msgId : null;
        const chunks = text ? splitMessageText(text) : [''];
        let sent = 0;

        sendingRef.current = true;
        updateDraft('');

        try {
            for (let i = 0; i < chunks.length; i++) {
                const body: {
                    text: string;
                    reply_to_message_id?: string;
                    attachment_ids?: string[];
                } = { text: chunks[i] };

                if (i === 0) {
                    if (replyToID) {
                        body.reply_to_message_id = replyToID;
                    }
                    if (attachmentIDs.length > 0) {
                        body.attachment_ids = attachmentIDs;
                    }
                }

                const response = await apiFetch(`/api/chat/chats/${chatId}/messages`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(body),
                });

                if (!response.ok) {
                    if (currentChatIdRef.current === chatId) {
                        updateDraft(chunks.slice(i).join(''));
                    }
                    return;
                }

                sent++;
                if (i === 0 && replyToID && currentChatIdRef.current === chatId) {
                    clearReply();
                }
                if (i === 0 && attachmentIDs.length > 0) {
                    clearPendingAttachments(false);
                }
            }
        } catch (error) {
            console.warn('send message failed', error);
            if (currentChatIdRef.current === chatId) {
                updateDraft(chunks.slice(sent).join(''));
            }
        } finally {
            sendingRef.current = false;
        }
    };

    const handleSendClick = async () => {
        if (sendingRef.current) {
            return;
        }

        if (editingMessageIdRef.current !== null) {
            await handleEditSave();
            return;
        }

        await sendNewMessage();
    };

    const selectChat = async (chatId: string) => {
        setCurrentChatId(chatId);
        try {
            localStorage.setItem(SELECTED_CHAT_STORAGE_KEY, String(chatId));
        } catch (error) {
            console.warn('save selected chat failed', error);
        }

        messageRequestIDRef.current += 1;
        oldestMessageIDRef.current = null;
        hasMoreMessagesRef.current = false;
        loadingOlderRef.current = false;
        pendingScrollRef.current = null;
        scrollAdjustRef.current = null;

        // resetAttachments + revokeAttachmentCache
        clearPendingAttachments(true);
        setLightbox(null);
        mediaCache.revokeAll();

        exitEditMode();
        clearReply();
        hideMessageContextMenu();
        exitSelectionMode();

        clearMessagesPlaceholder('Загрузка сообщений…');
        commitMessages([]);

        const selectedChat = allChatsRef.current.find(chat => chat.id === chatId) || null;
        updateChatHeading(selectedChat);
        setMessagesGroupChat(Boolean(selectedChat && selectedChat.is_group));
        oldestMessageIDRef.current = null;
        hasMoreMessagesRef.current = false;

        const requestID = messageRequestIDRef.current;
        const data = await apiRequest<MessagesResponse>(
            `/api/chat/chats/${chatId}/messages?count=${MESSAGE_PAGE_SIZE}`,
        );

        if (currentChatIdRef.current !== chatId || messageRequestIDRef.current !== requestID) {
            return;
        }

        if (!data || !data.messages) {
            setPlaceholder({ kind: 'compact', text: 'Не удалось загрузить сообщения.' });
            commitMessages([]);
            return;
        }

        if (data.messages.length === 0) {
            commitMessages([]);
            setPlaceholder({
                kind: 'empty',
                title: 'Сообщений пока нет',
                text: 'Напишите первое сообщение.',
            });
            oldestMessageIDRef.current = null;
            hasMoreMessagesRef.current = false;
            return;
        }

        const history = data.messages;
        const chronological = history.slice().reverse().map(convertHistoryMessage);
        commitMessages(chronological);
        setPlaceholder(null);
        oldestMessageIDRef.current = String(history[history.length - 1].id);
        hasMoreMessagesRef.current = history.length === MESSAGE_PAGE_SIZE;
        pendingScrollRef.current = 'bottom';
    };

    const clearMessagesPlaceholder = (text: string) => {
        setPlaceholder({ kind: 'compact', text });
    };

    const forgetSelectedChat = (chatID: string) => {
        try {
            if (localStorage.getItem(SELECTED_CHAT_STORAGE_KEY) === String(chatID)) {
                localStorage.removeItem(SELECTED_CHAT_STORAGE_KEY);
            }
        } catch (error) {
            console.warn('clear selected chat failed', error);
        }
    };

    const restoreSelectedChat = async (): Promise<boolean> => {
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

        const chat = allChatsRef.current.find(item => String(item.id) === storedChatID);
        if (!chat) {
            forgetSelectedChat(storedChatID);
            return false;
        }

        await selectChat(chat.id);
        return true;
    };

    const loadChats = async (): Promise<ChatsResponse | null> => {
        let url = '/api/chat/chats';
        if (currentChatFilterRef.current === 'personal' || currentChatFilterRef.current === 'group') {
            url = `/api/chat/chats?filter=${currentChatFilterRef.current}`;
        }

        const data = await apiRequest<ChatsResponse>(url);
        if (data && data.chats) {
            const chats = data.chats;
            commitChats(chats);
            setChatsLoaded(true);

            if (currentChatIdRef.current) {
                const currentChat = chats.find(chat => chat.id === currentChatIdRef.current);
                if (currentChat) {
                    updateChatHeading(currentChat);
                }
            }
        }

        return data;
    };

    const setChatFilter = (filter: string) => {
        if (!['all', 'personal', 'group'].includes(filter)) {
            return;
        }
        currentChatFilterRef.current = filter as ChatFilter;
        setCurrentChatFilterState(filter as ChatFilter);
        void loadChats();
    };

    useEffect(() => {
        const nextGroupChatID = groupChat ? String(groupChat.id) : null;
        resetGroupMembersCache();
        setGroupLoadFailed(false);
        setGroupLoading(false);

        if (groupModalOpenRef.current) {
            closeGroupInfoModal();
        }

        if (nextGroupChatID) {
            preloadMembers(nextGroupChatID).catch(error => {
                console.warn('preload group members failed', error);
            });
        }
        // Runs when a different group chat becomes the active one.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [groupChat ? String(groupChat.id) : null]);

    const loadCurrentUserID = async (): Promise<boolean> => {
        try {
            const response = await apiFetch('/api/sso/me');
            if (response.status === 401) {
                return false;
            }

            const userID = getUserID();
            currentUserIDRef.current = userID;
            setCurrentUserID(userID);
            return getAccessToken() !== null;
        } catch (error) {
            console.warn('failed to resolve current user', error);
            return false;
        }
    };

    const handleServerEvent = (event: WsEvent) => {
        if (event.type === 'CREATE_MESSAGE' && event.payload) {
            const chats = allChatsRef.current;
            const chat = chats.find(item => item.id === event.chat_id);
            if (chat) {
                const nextChats = chats.map(item => (
                    item.id === event.chat_id
                        ? { ...item, last_message_at: new Date().toISOString() }
                        : item
                ));
                commitChats(nextChats);
            }

            if (event.chat_id === currentChatIdRef.current) {
                appendIncomingMessage(event.payload);
            }
        }

        if (event.chat_id === currentChatIdRef.current) {
            if (event.type === 'UPDATE_MESSAGE' && event.payload) {
                updateMessageText(String(event.payload.msg_id), event.payload.text || '');
            }
            if (event.type === 'DELETE_MESSAGE' && event.payload) {
                removeMessageElement(String(event.payload.msg_id));
                removeFromSelection(String(event.payload.msg_id));
            }
        }

        if (['CREATE_CHAT', 'DELETE_CHAT', 'UPDATE_CHAT'].includes(event.type)) {
            if (event.type === 'DELETE_CHAT') {
                forgetSelectedChat(event.chat_id);
            }
            void loadChats();
        }
    };

    const handleServerEventRef = useRef<(event: WsEvent) => void>(() => {});
    handleServerEventRef.current = handleServerEvent;

    const connectWebSocketRef = useRef<() => void>(() => {});
    const scheduleReconnect = () => {
        if (!mountedRef.current || reconnectTimerRef.current) {
            return;
        }
        reconnectTimerRef.current = window.setTimeout(() => {
            reconnectTimerRef.current = null;
            connectWebSocketRef.current();
        }, 3000);
    };

    const connectWebSocket = () => {
        if (!mountedRef.current) {
            return;
        }
        openWebSocket('/ws/').then(socket => {
            if (!mountedRef.current) {
                socket.close();
                return;
            }
            socketRef.current = socket;
            socket.onmessage = event => {
                try {
                    handleServerEventRef.current(JSON.parse(event.data as string) as WsEvent);
                } catch (error) {
                    console.warn('failed to handle socket event', error);
                }
            };
            socket.onclose = () => {
                if (!mountedRef.current) {
                    return;
                }
                scheduleReconnect();
            };
        }).catch(error => {
            const authFailed = Boolean(error && (error as AuthError).authFailed);
            if (authFailed || !mountedRef.current) {
                return;
            }
            scheduleReconnect();
        });
    };
    connectWebSocketRef.current = connectWebSocket;

    useEffect(() => {
        mountedRef.current = true;

        const init = async () => {
            const authenticated = await loadCurrentUserID();
            if (!authenticated || !mountedRef.current) {
                return;
            }

            const chats = await loadChats();
            if (!mountedRef.current) {
                return;
            }
            if (chats && Array.isArray(chats.chats)) {
                await restoreSelectedChat();
            }
            if (!mountedRef.current) {
                return;
            }
            connectWebSocketRef.current();
        };

        void init();

        return () => {
            mountedRef.current = false;
            if (reconnectTimerRef.current) {
                window.clearTimeout(reconnectTimerRef.current);
                reconnectTimerRef.current = null;
            }
            if (socketRef.current) {
                socketRef.current.onmessage = null;
                socketRef.current.onclose = null;
                socketRef.current.close();
                socketRef.current = null;
            }
            if (highlightTimerRef.current) {
                window.clearTimeout(highlightTimerRef.current);
                highlightTimerRef.current = null;
            }
            pendingAttachmentsRef.current.forEach(item => {
                if (item.previewURL) {
                    URL.revokeObjectURL(item.previewURL);
                }
            });
            document.body.style.overflow = '';
            mediaCache.revokeAll();
        };
        // The page is initialized once per mount.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const handleNewChatClick = (event: ReactMouseEvent<HTMLButtonElement>) => {
        event.stopPropagation();
        setNewChatMenuOpen(open => !open);
    };

    const closeNewChatMenu = () => setNewChatMenuOpen(false);

    const closePersonalModal = () => setPersonalOpen(false);
    const closeGroupModal = () => setGroupOpen(false);

    const openPersonalChatModal = () => {
        closeNewChatMenu();
        setPersonalValue('');
        setPersonalOpen(true);
    };

    const openGroupChatModal = () => {
        closeNewChatMenu();
        setGroupName('');
        setGroupUsers('');
        setGroupOpen(true);
    };

    const chatIdFromLocation = (locationHeader: string | null): string | null => {
        if (!locationHeader) {
            return null;
        }
        const parts = locationHeader.split('/');
        return parts[parts.length - 1] || null;
    };

    const createChat = async (url: string, body: unknown, closeModal: () => void) => {
        isCreatingChatRef.current = true;

        try {
            const response = await apiFetch(url, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });

            if (!response || !response.ok) {
                const errorText = response ? await response.text() : '';
                window.alert(errorText || 'Не удалось создать чат.');
                return;
            }

            const locationHeader = response.headers.get('Location');
            closeModal();
            await loadChats();

            const chatId = chatIdFromLocation(locationHeader);
            if (chatId) {
                await selectChat(chatId);
            }
        } catch (error) {
            console.error(error);
            window.alert('Произошла ошибка при создании чата.');
        } finally {
            isCreatingChatRef.current = false;
        }
    };

    const submitCreatePersonalChat = () => {
        if (isCreatingChatRef.current) {
            return;
        }
        const userName = personalValue.trim();
        if (!userName) {
            window.alert('Укажите имя пользователя.');
            return;
        }
        void createChat('/api/chat/chats/personal', { user_name: userName }, closePersonalModal);
    };

    const submitCreateGroupChat = () => {
        if (isCreatingChatRef.current) {
            return;
        }
        const name = groupName.trim();
        if (!name) {
            window.alert('Укажите название группового чата.');
            return;
        }

        const userNames = groupUsers
            .split(/\r?\n/)
            .map(user => user.trim())
            .filter(user => user.length > 0);

        if (userNames.length === 0) {
            window.alert('Укажите хотя бы одно имя пользователя.');
            return;
        }

        void createChat('/api/chat/chats/group', { name, user_names: userNames }, closeGroupModal);
    };

    const handleInputAreaDragOver = (event: DragEvent<HTMLDivElement>) => {
        if (!event.dataTransfer.types.includes('Files')) {
            return;
        }
        event.preventDefault();
        setInputDragOver(true);
    };

    const handleInputAreaDragLeave = (event: DragEvent<HTMLDivElement>) => {
        const related = event.relatedTarget;
        if (!(related instanceof Node) || !event.currentTarget.contains(related)) {
            setInputDragOver(false);
        }
    };

    const handleInputAreaDrop = (event: DragEvent<HTMLDivElement>) => {
        if (!event.dataTransfer.files.length) {
            return;
        }
        event.preventDefault();
        setInputDragOver(false);
        addAttachmentFiles(event.dataTransfer.files);
    };

    const handleInputKeyDown = (event: ReactKeyboardEvent<HTMLTextAreaElement>) => {
        if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) {
            return;
        }
        event.preventDefault();
        void handleSendClick();
    };

    const handleContextReply = () => {
        const current = contextMenu;
        if (!current) {
            return;
        }
        hideMessageContextMenu();
        startReply(current.message);
    };

    const handleContextForward = () => {
        const current = contextMenu;
        if (!current) {
            return;
        }
        const id = current.message.id;
        hideMessageContextMenu();
        void openForwardModal([id]);
    };

    const handleContextSelect = () => {
        const current = contextMenu;
        if (!current) {
            return;
        }
        const id = current.message.id;
        hideMessageContextMenu();
        enterSelectionMode(id);
    };

    const handleContextEdit = () => {
        const current = contextMenu;
        if (!current || !current.message.isOwn || current.message.isForwarded) {
            return;
        }
        const message = current.message;
        hideMessageContextMenu();
        enterEditMode(message.id, message.text);
    };

    const handleContextDelete = async () => {
        const current = contextMenu;
        if (!current || !current.message.canDelete) {
            return;
        }
        const id = current.message.id;
        hideMessageContextMenu();
        try {
            await handleDeleteMessage(id);
        } catch (error) {
            console.warn('delete message failed', error);
            window.alert('Не удалось удалить сообщение.');
        }
    };

    const sortedChats = [...allChats].sort((a, b) =>
        new Date(b.last_message_at).getTime() - new Date(a.last_message_at).getTime());

    const headingName = headingChat ? chatDisplayName(headingChat) : 'Выберите чат';
    const headingMeta = headingChat
        ? (headingChat.is_group ? 'Групповой чат' : 'Личный чат')
        : 'Откройте диалог слева';
    const groupLabel = groupChat
        ? (((groupChat.name || 'Группа').trim()) || 'Группа')
        : 'Группа';

    const replyAuthor = replyToMessage
        ? (currentUserID && replyToMessage.userId
            && String(replyToMessage.userId) === String(currentUserID)
            ? 'Я'
            : (replyToMessage.userName || String(replyToMessage.userId || '')))
        : '';
    const replyPreviewText = replyToMessage
        ? (replyToMessage.text || ((replyToMessage.attachmentCount || 0) > 0 ? 'Вложение' : ''))
        : '';

    const editing = editingMessageId !== null;
    const selectionCount = selectedMessageIDs.size;
    const groupMembersLoadedForChat = Boolean(
        groupChat
        && groupMembersLoaded
        && groupMembersChatID === String(groupChat.id),
    );
    const lightboxOpen = lightbox !== null;
    const lightboxItems = lightbox ? lightbox.items : [];
    const lightboxIndex = lightbox ? lightbox.index : 0;

    const closeLightbox = useCallback(() => setLightbox(null), []);

    const showPreviousLightbox = () => {
        setLightbox(current => {
            if (!current || current.items.length < 2) {
                return current;
            }
            return {
                ...current,
                index: (current.index - 1 + current.items.length) % current.items.length,
            };
        });
    };

    const showNextLightbox = () => {
        setLightbox(current => {
            if (!current || current.items.length < 2) {
                return current;
            }
            return {
                ...current,
                index: (current.index + 1) % current.items.length,
            };
        });
    };

    const contextMessage = contextMenu ? contextMenu.message : null;
    const contextLeft = contextMenu ? (contextMenu.left ?? contextMenu.clientX) : 0;
    const contextTop = contextMenu ? (contextMenu.top ?? contextMenu.clientY) : 0;

    return (
        <>
            <SiteNav />

            <div id="sidebar">
                <div id="chat-header">
                    <h3>Чаты</h3>
                    <div id="new-chat-controls">
                        <button
                            type="button"
                            id="new-chat-btn"
                            title="Создать новый чат"
                            aria-label="Создать новый чат"
                            onClick={handleNewChatClick}
                        >
                            <svg className="new-chat-icon" viewBox="0 0 24 24" aria-hidden="true">
                                <path d="M12 5v14M5 12h14" />
                            </svg>
                        </button>
                        <div
                            id="new-chat-menu"
                            className={newChatMenuOpen ? 'active' : undefined}
                            ref={newChatMenuRef}
                        >
                            <button type="button" id="new-personal-chat-btn" onClick={openPersonalChatModal}>
                                Личный чат
                            </button>
                            <button type="button" id="new-group-chat-btn" onClick={openGroupChatModal}>
                                Групповой чат
                            </button>
                        </div>
                    </div>
                </div>
                <div id="chat-filters">
                    {(['all', 'personal', 'group'] as const).map(filter => (
                        <button
                            key={filter}
                            type="button"
                            className={`filter-btn${currentChatFilter === filter ? ' active' : ''}`}
                            data-filter={filter}
                            onClick={() => setChatFilter(filter)}
                        >
                            {filter === 'all' ? 'Все' : filter === 'personal' ? 'Личные' : 'Группы'}
                        </button>
                    ))}
                </div>
                <div id="chats-list">
                    {!chatsLoaded ? null : sortedChats.length === 0 ? (
                        <div className="chats-empty">
                            <div className="chats-empty-icon" aria-hidden="true">
                                <svg viewBox="0 0 24 24">
                                    <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
                                </svg>
                            </div>
                            <strong>Пока нет чатов</strong>
                            <span>Нажмите «+», чтобы начать общение.</span>
                        </div>
                    ) : (
                        sortedChats.map(chat => {
                            const chatName = chatDisplayName(chat);
                            const isActive = chat.id === currentChatId;
                            return (
                                <div
                                    key={chat.id}
                                    className={`chat-item${isActive ? ' active' : ''}`}
                                    tabIndex={0}
                                    role="button"
                                    aria-label={chatName}
                                    aria-current={isActive ? 'true' : undefined}
                                    onClick={() => { void selectChat(chat.id); }}
                                    onKeyDown={(event) => {
                                        if (event.key === 'Enter' || event.key === ' ') {
                                            event.preventDefault();
                                            void selectChat(chat.id);
                                        }
                                    }}
                                >
                                    <Avatar
                                        variant="chat"
                                        userID={chat.is_group ? null : chat.interlocutor_id}
                                        label={chatName}
                                        className={chat.is_group
                                            ? 'chat-avatar chat-avatar-group'
                                            : 'chat-avatar'}
                                    />
                                    <div className="chat-info">
                                        <strong>{chatName}</strong>
                                        <span className="chat-time">{formatChatTime(chat.last_message_at)}</span>
                                    </div>
                                </div>
                            );
                        })
                    )}
                </div>
            </div>

            <div id="chat-window">
                <div id="chat-topbar">
                    <div className="chat-heading">
                        <span id="chat-heading-name">{headingName}</span>
                        <span id="chat-heading-meta">{headingMeta}</span>
                    </div>

                    <button
                        type="button"
                        id="group-info-btn"
                        hidden={!groupChat}
                        title={groupChat ? `Информация о группе «${groupChat.name || 'Группа'}»` : undefined}
                        onClick={() => { void openGroupInfo(); }}
                    >
                        <span
                            id="group-info-avatar"
                            className="group-info-avatar"
                            aria-hidden="true"
                            style={groupChat ? { backgroundColor: groupColor(groupLabel) } : undefined}
                        >
                            {groupChat ? firstLetter(groupLabel) : ''}
                        </span>
                        <span id="group-info-name">О группе</span>
                    </button>
                </div>

                <div id="selection-bar" className={selectionMode ? 'active' : undefined}>
                    <span id="selection-count">Выбрано: {selectionCount}</span>
                    <div id="selection-actions">
                        <button
                            type="button"
                            id="selection-forward-btn"
                            disabled={selectionCount === 0}
                            onClick={openForwardModalForSelection}
                        >
                            {selectionCount > 0 ? `Переслать (${selectionCount})` : 'Переслать'}
                        </button>
                        <button type="button" id="selection-cancel-btn" onClick={exitSelectionMode}>
                            Отмена
                        </button>
                    </div>
                </div>

                <div
                    id="messages"
                    className={`${messagesGroupChat ? 'group-chat' : ''}${selectionMode ? ' selection-mode' : ''}`.trim()}
                    ref={messagesDivRef}
                    onClick={handleMessagesClick}
                    onContextMenu={handleMessagesContextMenu}
                    onScroll={(event) => {
                        if (event.currentTarget.scrollTop <= 80) {
                            void loadOlderMessagesRef.current();
                        }
                    }}
                >
                    {messages.length === 0 && placeholder ? (
                        <MessagesPlaceholderView placeholder={placeholder} />
                    ) : (
                        messages.map(message => (
                            <MessageItem
                                key={message.msgId}
                                message={message}
                                currentUserID={currentUserID}
                                selected={selectedMessageIDs.has(String(message.msgId))}
                                selectionMode={selectionMode}
                                highlighted={highlightId === String(message.msgId)}
                                mediaCache={mediaCache}
                                onFocusMessage={focusMessage}
                                onOpenLightbox={(images, index) => setLightbox({ items: images, index })}
                                showAttachmentStatus={showAttachmentStatus}
                            />
                        ))
                    )}
                </div>

                <div
                    id="input-area"
                    className={inputDragOver ? 'drag-over' : undefined}
                    style={{ display: currentChatId ? 'flex' : 'none' }}
                    onDragOver={handleInputAreaDragOver}
                    onDragLeave={handleInputAreaDragLeave}
                    onDrop={handleInputAreaDrop}
                >
                    <div
                        id="reply-preview"
                        style={{ display: replyToMessage ? 'flex' : 'none' }}
                    >
                        <div id="reply-preview-content">
                            <div id="reply-preview-author">
                                {replyToMessage ? `${replyAuthor}:` : ''}
                            </div>
                            <div id="reply-preview-text">{replyPreviewText}</div>
                        </div>
                        <button type="button" id="cancel-reply" title="Отменить ответ" onClick={clearReply}>
                            ×
                        </button>
                    </div>

                    <div
                        id="attachment-preview"
                        className="chat-attachments-preview"
                        hidden={pendingAttachments.length === 0}
                    >
                        {pendingAttachments.map(item => {
                            const isDocument = item.kind === 'document';
                            return (
                                <div
                                    key={item.key}
                                    className={`chat-attachment ${isDocument ? 'document' : ''} ${item.status}`}
                                    title={item.status === 'error' ? (item.error || 'Ошибка загрузки') : undefined}
                                >
                                    {isDocument ? (
                                        <>
                                            <span className="chat-attachment-ext">
                                                {fileExtension(item.fileName)}
                                            </span>
                                            <span className="chat-attachment-name" title={item.fileName}>
                                                {item.fileName}
                                            </span>
                                        </>
                                    ) : (
                                        <img src={item.previewURL} alt="" />
                                    )}
                                    <button
                                        type="button"
                                        className="chat-attachment-remove"
                                        aria-label="Удалить файл"
                                        onClick={() => removeAttachment(item)}
                                    >
                                        ×
                                    </button>
                                    {item.status === 'uploading' && (
                                        <span className="chat-attachment-state">Загрузка…</span>
                                    )}
                                    {item.status === 'error' && (
                                        <span className="chat-attachment-state error">Ошибка</span>
                                    )}
                                </div>
                            );
                        })}
                    </div>

                    <div
                        id="attachment-status"
                        className={`attachment-status${attachmentStatus.kind ? ` ${attachmentStatus.kind}` : ''}`}
                        role="status"
                    >
                        {attachmentStatus.text}
                    </div>

                    <div id="input-row">
                        <button
                            type="button"
                            id="chat-attach-btn"
                            className="chat-attach-btn"
                            title="Прикрепить файл"
                            aria-label="Прикрепить файл"
                            hidden={editing}
                            onClick={() => attachInputRef.current?.click()}
                        >
                            <svg viewBox="0 0 24 24" aria-hidden="true">
                                <path d="M21.4 11.6l-8.5 8.5a6 6 0 0 1-8.5-8.5l8.6-8.6a4 4 0 1 1 5.7 5.7l-8.6 8.6a2 2 0 0 1-2.8-2.8l7.8-7.8" />
                            </svg>
                        </button>
                        <input
                            type="file"
                            id="chat-attach-input"
                            className="visually-hidden"
                            multiple
                            disabled={editing}
                            ref={attachInputRef}
                            onChange={(event) => {
                                addAttachmentFiles(event.currentTarget.files);
                                event.currentTarget.value = '';
                            }}
                        />
                        <textarea
                            id="msg-input"
                            rows={1}
                            placeholder="Введите сообщение..."
                            ref={msgInputRef}
                            value={draft}
                            onChange={(event) => updateDraft(event.target.value)}
                            onKeyDown={handleInputKeyDown}
                            onPaste={(event) => {
                                const files = Array.from(event.clipboardData.files || []);
                                if (files.length === 0) {
                                    return;
                                }
                                event.preventDefault();
                                addAttachmentFiles(files);
                            }}
                        />
                        <button type="button" id="send-btn" onClick={() => { void handleSendClick(); }}>
                            {editing ? 'Сохранить' : 'Отправить'}
                        </button>
                        <button
                            type="button"
                            id="cancel-edit"
                            style={{ display: editing ? 'inline-block' : 'none' }}
                            onClick={exitEditMode}
                        >
                            Отмена
                        </button>
                    </div>
                </div>
            </div>

            <CreateChatModals
                personalOpen={personalOpen}
                personalValue={personalValue}
                onPersonalChange={setPersonalValue}
                onPersonalSubmit={submitCreatePersonalChat}
                onClosePersonal={closePersonalModal}
                groupOpen={groupOpen}
                groupName={groupName}
                onGroupNameChange={setGroupName}
                groupUsers={groupUsers}
                onGroupUsersChange={setGroupUsers}
                onGroupSubmit={submitCreateGroupChat}
                onCloseGroup={closeGroupModal}
            />

            <ForwardModal
                open={forwardOpen}
                title={forwardTitle}
                list={forwardList}
                targetChatID={forwardTargetChatID}
                messageCount={forwardMessageIDs.length}
                submitting={forwardSubmitting}
                error={forwardError}
                onSelectChat={selectForwardChat}
                onSubmit={() => { void submitForward(); }}
                onClose={closeForwardModal}
            />

            <GroupInfoModal
                open={groupModalOpen}
                chat={groupChat}
                members={groupMembers}
                membersLoadedForChat={groupMembersLoadedForChat}
                loading={groupLoading}
                loadFailed={groupLoadFailed}
                status={groupStatus}
                currentUserID={currentUserID}
                onClose={closeGroupInfoModal}
                onKick={(member) => { void kickMember(member); }}
            />

            <div
                id="msg-context-menu"
                ref={contextMenuRef}
                style={contextMenu
                    ? { display: 'block', left: `${contextLeft}px`, top: `${contextTop}px` }
                    : { display: 'none' }}
            >
                <button
                    type="button"
                    id="ctx-reply"
                    style={contextMenu ? { display: 'block' } : undefined}
                    onClick={handleContextReply}
                >
                    Ответить
                </button>
                <button
                    type="button"
                    id="ctx-forward"
                    style={contextMenu ? { display: 'block' } : undefined}
                    onClick={handleContextForward}
                >
                    Переслать
                </button>
                <button
                    type="button"
                    id="ctx-select"
                    style={contextMenu ? { display: 'block' } : undefined}
                    onClick={handleContextSelect}
                >
                    Выбрать несколько
                </button>
                <button
                    type="button"
                    id="ctx-edit"
                    style={{
                        display: contextMessage && contextMessage.isOwn && !contextMessage.isForwarded
                            ? 'block'
                            : 'none',
                    }}
                    onClick={handleContextEdit}
                >
                    Изменить
                </button>
                <button
                    type="button"
                    id="ctx-delete"
                    style={{ display: contextMessage && contextMessage.canDelete ? 'block' : 'none' }}
                    onClick={() => { void handleContextDelete(); }}
                >
                    Удалить
                </button>
            </div>

            <ChatLightbox
                open={lightboxOpen}
                items={lightboxItems}
                index={lightboxIndex}
                mediaCache={mediaCache}
                onClose={closeLightbox}
                onPrevious={showPreviousLightbox}
                onNext={showNextLightbox}
            />
        </>
    );
}

function MessagesPlaceholderView({ placeholder }: { placeholder: MessagesPlaceholder }) {
    if (placeholder.kind === 'compact') {
        return (
            <div className="messages-empty messages-empty-compact">
                <p>{placeholder.text}</p>
            </div>
        );
    }

    if (placeholder.kind === 'empty') {
        return (
            <div className="messages-empty">
                <div className="messages-empty-icon" aria-hidden="true">
                    <svg viewBox="0 0 24 24">
                        <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
                    </svg>
                </div>
                <h2>{placeholder.title}</h2>
                <p>{placeholder.text}</p>
            </div>
        );
    }

    return (
        <div className="messages-empty">
            <div className="messages-empty-icon" aria-hidden="true">
                <svg viewBox="0 0 24 24">
                    <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
                </svg>
            </div>
            <h2>Выберите чат</h2>
            <p>Откройте диалог слева или создайте новый.</p>
        </div>
    );
}
