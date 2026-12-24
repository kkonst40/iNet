import { getAvatars } from './api';

// Author avatars are fetched in batches from svc-profile. While a batch is in
// flight (or when no photo exists) components show the first letter.
const BATCH_SIZE = 100;

const avatarURLs = new Map<string, string | null>();
const queuedUserIDs = new Set<string>();
const requestedUserIDs = new Set<string>();
const listeners = new Set<() => void>();
let flushScheduled = false;

function notify(): void {
    listeners.forEach(listener => listener());
}

export function subscribeAvatarStore(listener: () => void): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

export function getAvatarURL(userID: string | null | undefined): string | null | undefined {
    if (!userID) {
        return null;
    }
    return avatarURLs.get(String(userID));
}

export function primeAvatar(userID: string | number | null | undefined, url: string | null | undefined): void {
    const id = userID ? String(userID) : '';
    if (!id) {
        return;
    }

    avatarURLs.set(id, url || null);
    notify();
}

export function requestAvatar(userID: string): void {
    if (!userID || avatarURLs.has(userID) || requestedUserIDs.has(userID) || queuedUserIDs.has(userID)) {
        return;
    }

    queuedUserIDs.add(userID);
    if (!flushScheduled) {
        flushScheduled = true;
        queueMicrotask(() => {
            void flushAvatarQueue();
        });
    }
}

async function flushAvatarQueue(): Promise<void> {
    flushScheduled = false;

    const userIDs = [...queuedUserIDs];
    queuedUserIDs.clear();
    if (userIDs.length === 0) {
        return;
    }

    userIDs.forEach(userID => requestedUserIDs.add(userID));

    try {
        for (let i = 0; i < userIDs.length; i += BATCH_SIZE) {
            await loadAvatars(userIDs.slice(i, i + BATCH_SIZE));
        }
    } catch (error) {
        console.warn('avatar load failed', error);
    } finally {
        userIDs.forEach(userID => requestedUserIDs.delete(userID));
        notify();

        if (queuedUserIDs.size > 0) {
            flushScheduled = true;
            queueMicrotask(() => {
                void flushAvatarQueue();
            });
        }
    }
}

async function loadAvatars(userIDs: string[]): Promise<void> {
    const data = await getAvatars(userIDs);
    const avatars = data && Array.isArray(data.avatars) ? data.avatars : [];
    const seen = new Set<string>();

    avatars.forEach(item => {
        if (!item || !item.user_id) {
            return;
        }

        const userID = String(item.user_id);
        seen.add(userID);
        avatarURLs.set(
            userID,
            typeof item.avatar_url === 'string' && item.avatar_url ? item.avatar_url : null,
        );
    });

    userIDs.forEach(userID => {
        if (!seen.has(userID)) {
            avatarURLs.set(userID, null);
        }
    });
}
