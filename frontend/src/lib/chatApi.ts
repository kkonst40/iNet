import { apiFetch } from './auth';
import type { Chat, ChatUser, HistoryMessage } from './types';

// Chat API wrappers keep the original page's semantics: failures are represented
// as null and 204 responses as an empty object.
export async function apiRequest<T = unknown>(
    url: string,
    method = 'GET',
    body: unknown = null,
): Promise<T | null> {
    const options: RequestInit = {
        method,
        headers: { 'Content-Type': 'application/json' },
    };

    if (body) {
        options.body = JSON.stringify(body);
    }

    try {
        const response = await apiFetch(url, options);
        if (!response.ok) {
            return null;
        }
        if (response.status === 204) {
            return {} as T;
        }

        return await response.json() as T;
    } catch {
        return null;
    }
}

export async function forwardMessage(targetChatID: string, messageID: string): Promise<void> {
    const response = await apiFetch(
        `/api/chat/chats/${targetChatID}/messages/forward`,
        {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ message_id: messageID }),
        },
    );

    if (!response.ok) {
        throw new Error(`forward failed: ${response.status}`);
    }
}

export interface ChatsResponse {
    chats?: Chat[];
}

export interface MessagesResponse {
    messages?: HistoryMessage[];
}

export interface ChatUsersResponse {
    users?: ChatUser[];
}
