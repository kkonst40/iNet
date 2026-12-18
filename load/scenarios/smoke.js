import { check, sleep } from 'k6';
import { env, envInt } from '../lib/config.js';
import { seed } from '../lib/seed-data.js';
import { createSession } from '../lib/auth.js';
import { chatText } from '../lib/content.js';
import { randomInt } from '../lib/util.js';
import { writeSummary } from '../lib/report.js';

// Быстрая проверка после seed: логин, лента, лайк, сообщение в чат.
// Запуск из корня репозитория: k6 run load/scenarios/smoke.js

const VUS = envInt('VUS', 1);
const DURATION = env('DURATION', '30s');
const SLEEP_SECONDS = envInt('SLEEP_SECONDS', 2);

if (seed.users.length < VUS) {
    throw new Error(
        'В seed-пуле ' + seed.users.length + ' пользователей, а VUS=' + VUS +
        '. Нужен отдельный пользователь на каждый VU: пересоздайте пул (load/run.sh seed --users ' + VUS +
        ' или load/run.ps1 seed -Users ' + VUS + ')'
    );
}

export const options = {
    vus: VUS,
    duration: DURATION,
    thresholds: {
        checks: ['rate==1'],
        http_req_failed: ['rate==0'],
        api_errors: ['count==0'],
    },
    tags: { load_profile: 'smoke' },
};

let session = null;
let user = null;
let markerSeq = 0;

export default function () {
    if (session === null) {
        user = seed.users[(__VU - 1) % seed.users.length];
        session = createSession(user, { tags: { load_profile: 'smoke' } });
        const loginRes = session.login();
        check(loginRes, { 'login 200': function (r) { return r.status === 200; } });
        if (loginRes.status !== 200) {
            sleep(SLEEP_SECONDS);
            return;
        }
    }

    const feedRes = session.request('feed', 'feed_read', 'GET', '/api/feed/feed?count=10', {
        expectedStatuses: [200],
    });
    check(feedRes, { 'feed 200': function (r) { return r.status === 200; } });

    let postId = null;
    try {
        const body = feedRes.json();
        if (body && body.posts && body.posts.length > 0) {
            postId = body.posts[randomInt(0, body.posts.length - 1)].id;
        }
    } catch (e) {
        postId = null;
    }
    if (!postId && seed.posts && seed.posts.length > 0) {
        postId = seed.posts[randomInt(0, seed.posts.length - 1)];
    }

    if (postId) {
        const likeRes = session.request(
            'feed',
            'like',
            'POST',
            '/api/feed/posts/' + postId + '/likes',
            { expectedStatuses: [200] }
        );
        check(likeRes, { 'like 200': function (r) { return r.status === 200; } });
    } else {
        check(null, { 'post available': function () { return false; } });
    }

    const myChats = seed.user_chats[user.login] || [];
    if (myChats.length > 0) {
        const chatId = myChats[randomInt(0, myChats.length - 1)];
        markerSeq++;
        const marker = 'lt-smoke-' + seed.run_id + '-' + __VU + '-' + markerSeq;
        const msgRes = session.request(
            'chat',
            'message_send',
            'POST',
            '/api/chat/chats/' + chatId + '/messages',
            { body: { text: chatText(marker) }, expectedStatuses: [204] }
        );
        check(msgRes, { 'message 204': function (r) { return r.status === 204; } });
    } else {
        check(null, { 'chat available': function () { return false; } });
    }

    const profileRes = session.request('profile', 'profile_me', 'GET', '/api/profile/me', {
        expectedStatuses: [200],
    });
    check(profileRes, { 'profile 200': function (r) { return r.status === 200; } });

    sleep(SLEEP_SECONDS);
}

export function handleSummary(data) {
    return writeSummary(data, {
        profile: 'smoke',
        config: {
            vus: VUS,
            duration: DURATION,
            sleep_seconds: SLEEP_SECONDS,
            seed_run_id: seed.run_id,
        },
    });
}
