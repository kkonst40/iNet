import { Counter, Trend } from 'k6/metrics';

// Кастомные метрики прогона. Имена попадают в отчёт k6 и в Prometheus с
// префиксом k6_ (например, k6_feed_latency_p95).
export const metrics = {
    apiErrors: new Counter('api_errors'),
    actionsTotal: new Counter('actions'),
    postsCreated: new Counter('posts_created'),
    commentsCreated: new Counter('comments_created'),
    likes: new Counter('likes'),
    messagesSent: new Counter('messages_sent'),
    mediaUploads: new Counter('media_uploads'),
    wsEventsReceived: new Counter('ws_events_received'),
    wsMessagesSent: new Counter('ws_messages_sent'),
    wsConnectFailures: new Counter('ws_connect_failures'),

    feedLatency: new Trend('feed_latency', true),
    postCreateLatency: new Trend('post_create_latency', true),
    commentLatency: new Trend('comment_latency', true),
    chatSendLatency: new Trend('chat_send_latency', true),
    photoUploadLatency: new Trend('photo_upload_latency', true),
    profileLatency: new Trend('profile_latency', true),
    wsDeliveryMs: new Trend('ws_delivery_ms', true),
};
