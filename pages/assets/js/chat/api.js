// HTTP-обёртки страницы чата. Авторизацию, refresh и редирект на логин
// берёт на себя глобальный auth из /assets/js/auth.js.
export async function apiRequest(url, method = 'GET', body = null) {
    const options = {
        method,
        headers: { 'Content-Type': 'application/json' }
    };

    if (body) {
        options.body = JSON.stringify(body);
    }

    try {
        const response = await window.auth.apiFetch(url, options);
        if (!response.ok) {
            return null;
        }
        if (response.status === 204) {
            return {};
        }

        return await response.json();
    } catch (error) {
        return null;
    }
}

export async function forwardMessage(targetChatID, messageID) {
    const response = await window.auth.apiFetch(
        `/api/chat/chats/${targetChatID}/messages/forward`,
        {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ message_id: messageID })
        }
    );

    if (!response.ok) {
        throw new Error(`forward failed: ${response.status}`);
    }
}
