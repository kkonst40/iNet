// Общее состояние страницы чата. Отдельный модуль, чтобы фиче-модули
// не тянули друг друга только ради пары общих полей.
export const MESSAGE_MAX_CHARS = 4096;
export const MESSAGE_PAGE_SIZE = 50;

export const state = {
    currentChatId: null,
    editingMessageId: null,
    oldestMessageID: null,
    hasMoreMessages: false,
    loadingOlderMessages: false,
    messageRequestID: 0,
    socket: null,
    allChats: [],
    currentChatFilter: 'all',
    currentUserID: null,
    replyToMessage: null,
    isSending: false,
    selectionMode: false,
    selectedMessageIDs: new Set(),
    forwardMessageIDs: [],
    forwardTargetChatID: null,
    forwardInProgress: false,
    forwardChatsRequestID: 0,
};
