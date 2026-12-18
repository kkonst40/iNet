import http from 'k6/http';
import { createSession } from './auth.js';
import { metrics } from './metrics.js';
import { pick, pickWeighted } from './behavior.js';
import { bioText, chatText, commentText, postText } from './content.js';
import { parseLocationId, randomInt } from './util.js';
import { photoBinary } from './fixtures.js';

// Взвешенный профиль типичного пользователя: основную часть времени он читает
// ленту, реже ставит лайки, комментирует, пишет посты, заходит в профили и чаты.
const ACTION_WEIGHTS = [
    { weight: 55, value: 'feed_read' },
    { weight: 10, value: 'like' },
    { weight: 5, value: 'comment' },
    { weight: 2, value: 'post_create' },
    { weight: 8, value: 'profile' },
    { weight: 20, value: 'chat' },
];

export function createUserAgent(seedData, user, options) {
    options = options || {};
    const profile = options.profile || 'average';
    const session = createSession(user, { tags: { load_profile: profile } });

    const users = seedData.users || [];
    const otherUsers = [];
    for (let i = 0; i < users.length; i++) {
        if (users[i].login !== user.login) {
            otherUsers.push(users[i]);
        }
    }

    const myChatIds = (seedData.user_chats[user.login] || []).slice();
    const seenPosts = [];
    const seedPosts = seedData.posts || [];
    for (let i = 0; i < seedPosts.length && seenPosts.length < 120; i++) {
        seenPosts.push(seedPosts[i]);
    }

    let markerSeq = 0;

    function nextMarker(kind) {
        markerSeq++;
        return (
            'lt-' +
            seedData.run_id +
            '-' +
            kind +
            '-' +
            user.login +
            '-' +
            __VU +
            '-' +
            markerSeq +
            '-' +
            Math.floor(Math.random() * 1000000)
        );
    }

    function addPost(id) {
        if (!id) {
            return;
        }
        if (seenPosts.indexOf(id) === -1 && seenPosts.length < 300) {
            seenPosts.push(id);
        }
    }

    function pickPost() {
        if (seenPosts.length === 0) {
            return null;
        }
        return pick(seenPosts);
    }

    function uploadMedia(purpose) {
        const started = Date.now();
        const res = session.request(
            'media',
            'media_upload',
            'POST',
            '/api/media/uploads?purpose=' + purpose,
            {
                form: {
                    file: http.file(
                        photoBinary,
                        purpose === 'post' ? 'photo.png' : 'attachment.png',
                        'image/png'
                    ),
                },
                tags: { purpose: purpose },
                expectedStatuses: [201],
            }
        );
        metrics.photoUploadLatency.add(Date.now() - started, { purpose: purpose });
        if (res.status !== 201) {
            return null;
        }
        metrics.mediaUploads.add(1, { purpose: purpose });
        let asset = null;
        try {
            asset = res.json();
        } catch (e) {
            asset = null;
        }
        return asset && asset.id ? asset.id : null;
    }

    function readFeed() {
        const started = Date.now();
        const pages = Math.random() < 0.35 ? 2 : 1;
        let from = null;

        for (let p = 0; p < pages; p++) {
            const query = from
                ? '?from=' + encodeURIComponent(from) + '&count=20'
                : '?count=20';
            const res = session.request('feed', 'feed_read', 'GET', '/api/feed/feed' + query, {
                expectedStatuses: [200],
            });
            if (res.status !== 200) {
                break;
            }
            let body = null;
            try {
                body = res.json();
            } catch (e) {
                body = null;
            }
            if (body && body.posts) {
                for (let i = 0; i < body.posts.length; i++) {
                    addPost(body.posts[i].id);
                }
            }
            from = body && body.next_cursor ? body.next_cursor : null;
            if (!from) {
                break;
            }
        }
        metrics.feedLatency.add(Date.now() - started, { action: 'feed_read' });

        if (Math.random() < 0.25) {
            const postId = pickPost();
            if (postId) {
                session.request(
                    'feed',
                    'comments_read',
                    'GET',
                    '/api/feed/posts/' + postId + '/comments?count=20',
                    { expectedStatuses: [200] }
                );
            }
        }
    }

    function likeAction() {
        const postId = pickPost();
        if (!postId) {
            return;
        }
        const unlike = Math.random() < 0.15;
        const action = unlike ? 'unlike' : 'like';
        const res = session.request(
            'feed',
            action,
            unlike ? 'DELETE' : 'POST',
            '/api/feed/posts/' + postId + '/likes',
            { expectedStatuses: [200] }
        );
        if (res.status === 200) {
            metrics.likes.add(1, { action: action });
        }
    }

    function commentAction() {
        const postId = pickPost();
        if (!postId) {
            return;
        }
        const payload = { text: commentText() };

        if (Math.random() < 0.15) {
            const commentsRes = session.request(
                'feed',
                'comments_read',
                'GET',
                '/api/feed/posts/' + postId + '/comments?count=20',
                { expectedStatuses: [200] }
            );
            if (commentsRes.status === 200) {
                let comments = null;
                try {
                    comments = commentsRes.json('comments');
                } catch (e) {
                    comments = null;
                }
                if (comments && comments.length > 0) {
                    payload.parent_comment_id = pick(comments).id;
                }
            }
        }

        const started = Date.now();
        const res = session.request(
            'feed',
            'comment_create',
            'POST',
            '/api/feed/posts/' + postId + '/comments',
            { body: payload, expectedStatuses: [201] }
        );
        metrics.commentLatency.add(Date.now() - started);
        if (res.status === 201) {
            metrics.commentsCreated.add(1);
        }
    }

    function postCreateAction() {
        const started = Date.now();
        const photoIds = [];
        if (Math.random() < 0.3) {
            const mediaId = uploadMedia('post');
            if (mediaId) {
                photoIds.push(mediaId);
            }
        }

        const res = session.request('feed', 'post_create', 'POST', '/api/feed/posts', {
            body: { text: postText(), photo_ids: photoIds },
            expectedStatuses: [201],
        });
        metrics.postCreateLatency.add(Date.now() - started, {
            with_photo: photoIds.length > 0 ? 'yes' : 'no',
        });
        if (res.status === 201) {
            metrics.postsCreated.add(1);
            const postId = parseLocationId(res);
            if (postId) {
                addPost(postId);
            }
        }
    }

    function profileAction() {
        const sub = pickWeighted([
            { weight: 40, value: 'view' },
            { weight: 15, value: 'avatars' },
            { weight: 15, value: 'update' },
            { weight: 30, value: 'follow' },
        ]);

        const target = otherUsers.length > 0 ? pick(otherUsers) : null;

        if (sub === 'view') {
            const viewed = target || user;
            const started = Date.now();
            session.request(
                'profile',
                'profile_view',
                'GET',
                '/api/profile/profiles/' + viewed.id,
                { expectedStatuses: [200] }
            );
            metrics.profileLatency.add(Date.now() - started);
            return;
        }

        if (sub === 'avatars') {
            const ids = [];
            const count = randomInt(2, Math.min(8, users.length));
            for (let i = 0; i < count; i++) {
                const candidate = pick(users).id;
                if (ids.indexOf(candidate) === -1) {
                    ids.push(candidate);
                }
            }
            session.request(
                'profile',
                'avatars_batch',
                'GET',
                '/api/profile/avatars?ids=' + ids.join(','),
                { expectedStatuses: [200] }
            );
            return;
        }

        if (sub === 'update') {
            const started = Date.now();
            session.request('profile', 'profile_update', 'PUT', '/api/profile/me', {
                body: {
                    nickname: user.nickname || 'Load ' + user.login,
                    bio: bioText(),
                    birth_date: '',
                },
                expectedStatuses: [200],
            });
            metrics.profileLatency.add(Date.now() - started);
            return;
        }

        if (!target) {
            return;
        }
        const follow = Math.random() < 0.5;
        session.request(
            'feed',
            follow ? 'follow' : 'unfollow',
            follow ? 'PUT' : 'DELETE',
            '/api/feed/users/' + target.id + '/subscription',
            { expectedStatuses: follow ? [204, 409] : [204] }
        );
    }

    function chatAction() {
        if (myChatIds.length === 0) {
            profileAction();
            return;
        }
        const sub = pickWeighted([
            { weight: 15, value: 'list' },
            { weight: 30, value: 'read' },
            { weight: 50, value: 'send' },
            { weight: 5, value: 'attach' },
        ]);

        if (sub === 'list') {
            session.request('chat', 'chats_list', 'GET', '/api/chat/chats', {
                expectedStatuses: [200],
            });
            return;
        }

        const chatId = pick(myChatIds);

        if (sub === 'read') {
            session.request(
                'chat',
                'messages_read',
                'GET',
                '/api/chat/chats/' + chatId + '/messages?count=20',
                { expectedStatuses: [200] }
            );
            return;
        }

        if (sub === 'send') {
            const marker = nextMarker('chat');
            const started = Date.now();
            const res = session.request(
                'chat',
                'message_send',
                'POST',
                '/api/chat/chats/' + chatId + '/messages',
                { body: { text: chatText(marker) }, expectedStatuses: [204] }
            );
            metrics.chatSendLatency.add(Date.now() - started);
            if (res.status === 204) {
                metrics.messagesSent.add(1);
            }
            return;
        }

        const mediaId = uploadMedia('chat');
        if (!mediaId) {
            return;
        }
        const marker = nextMarker('chat');
        const started = Date.now();
        const res = session.request(
            'chat',
            'message_send',
            'POST',
            '/api/chat/chats/' + chatId + '/messages',
            {
                body: { text: chatText(marker), attachment_ids: [mediaId] },
                expectedStatuses: [204],
            }
        );
        metrics.chatSendLatency.add(Date.now() - started, { with_attachment: 'yes' });
        if (res.status === 204) {
            metrics.messagesSent.add(1);
        }
    }

    return {
        session: session,
        step: function () {
            const action = pickWeighted(ACTION_WEIGHTS);
            metrics.actionsTotal.add(1, { action: action });

            if (action === 'feed_read') {
                readFeed();
            } else if (action === 'like') {
                likeAction();
            } else if (action === 'comment') {
                commentAction();
            } else if (action === 'post_create') {
                postCreateAction();
            } else if (action === 'profile') {
                profileAction();
            } else {
                chatAction();
            }
        },
    };
}
