import ws from 'k6/ws';
import { wsBaseUrl } from './config.js';
import { chatText } from './content.js';
import { metrics } from './metrics.js';

// Одно WebSocket-соединение получателя из пары (receiver) на maxSessionMs.
// Пока соединение открыто, sender раз в интервал отправляет сообщение в их
// общий чат, а мы замеряем ws_delivery_ms от HTTP-ответа 204 до события
// CREATE_MESSAGE, полученного по WebSocket. Затем соединение закрывается —
// следующий вызов откроет новое и заново получит одноразовый ws-ticket.
export function runPairSession(pair, receiverSession, senderSession, opts) {
    const maxSessionMs = opts.maxSessionMs;
    const sendIntervalMs = opts.sendIntervalMs;
    const markerPrefix = opts.markerPrefix;

    const ticketRes = receiverSession.request('chat', 'ws_ticket', 'POST', '/api/chat/ws-ticket', {
        expectedStatuses: [200],
    });
    if (ticketRes.status !== 200) {
        metrics.wsConnectFailures.add(1, { stage: 'ticket' });
        return;
    }

    let ticket = '';
    try {
        ticket = ticketRes.json('ticket');
    } catch (e) {
        ticket = '';
    }
    if (!ticket) {
        metrics.wsConnectFailures.add(1, { stage: 'ticket' });
        return;
    }

    const url = wsBaseUrl() + '/ws/?ticket=' + encodeURIComponent(ticket);
    let opened = false;
    const pending = {};
    let seq = 0;

    try {
        ws.connect(url, { tags: { service: 'chat', action: 'ws_pair' } }, function (socket) {
            opened = true;
            let stopped = false;
            const deadline = Date.now() + maxSessionMs;

            function sendOne() {
                const now = Date.now();
                const keys = Object.keys(pending);
                for (let i = 0; i < keys.length; i++) {
                    if (now - pending[keys[i]] > 15000) {
                        delete pending[keys[i]];
                    }
                }

                seq++;
                const marker = markerPrefix + '-' + seq;
                pending[marker] = Date.now();
                const res = senderSession.request(
                    'chat',
                    'message_send',
                    'POST',
                    '/api/chat/chats/' + pair.chat_id + '/messages',
                    { body: { text: chatText(marker) }, expectedStatuses: [204] }
                );
                if (res.status === 204) {
                    metrics.wsMessagesSent.add(1, { source: 'ws_pair' });
                } else {
                    delete pending[marker];
                }
            }

            function scheduleNext(delay) {
                socket.setTimeout(function () {
                    if (stopped) {
                        return;
                    }
                    if (Date.now() >= deadline) {
                        stopped = true;
                        try {
                            socket.close();
                        } catch (e) {
                            // соединение уже закрыто
                        }
                        return;
                    }
                    sendOne();
                    scheduleNext(sendIntervalMs * (0.6 + Math.random() * 0.8));
                }, delay);
            }

            socket.on('message', function (data) {
                metrics.wsEventsReceived.add(1);
                let event = null;
                try {
                    event = JSON.parse(data);
                } catch (e) {
                    return;
                }
                if (!event || event.type !== 'CREATE_MESSAGE' || !event.payload) {
                    return;
                }
                const text = event.payload.text;
                if (typeof text !== 'string') {
                    return;
                }
                const match = text.match(/\[(lt-[^\]]+)\]/);
                if (!match) {
                    return;
                }
                const marker = match[1];
                if (pending[marker] !== undefined) {
                    metrics.wsDeliveryMs.add(Date.now() - pending[marker]);
                    delete pending[marker];
                }
            });

            socket.on('error', function () {
                metrics.wsConnectFailures.add(1, { stage: 'socket_error' });
            });

            socket.on('close', function () {
                stopped = true;
            });

            // Первое сообщение отправляем чуть позже, чтобы соединение точно
            // успело подписаться на события в hub.
            scheduleNext(500 + Math.random() * 1000);
        });
    } catch (e) {
        metrics.wsConnectFailures.add(1, { stage: 'connect' });
        return;
    }

    if (!opened) {
        metrics.wsConnectFailures.add(1, { stage: 'connect' });
    }
}
