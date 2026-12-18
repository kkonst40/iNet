import http from 'k6/http';
import { BASE_URL, env, envInt } from './lib/config.js';
import { createSession } from './lib/auth.js';
import { avatarBinary, photoBinary } from './lib/fixtures.js';
import { bioText, nicknameFor, postText } from './lib/content.js';
import { parseLocationId } from './lib/util.js';

// Подготовка пула для нагрузочных сценариев: пользователи, профили, подписки,
// посты (часть с фото), личные и групповые чаты. Запуск из корня репозитория:
//   k6 run load/seed.js
// Результат пишется в load/data/seed-<RUN_ID>.json и load/data/latest.json.
// Каждый запуск с новым RUN_ID создаёт новых пользователей lt_<RUN_ID>_<n>.

export const options = {
    vus: 1,
    iterations: 1,
    setupTimeout: '15m',
};

function makeRunId() {
    const raw = env('RUN_ID', '');
    if (raw) {
        return String(raw).replace(/[^A-Za-z0-9]/g, '').slice(0, 8) || 'run';
    }
    const alphabet = 'abcdefghijklmnopqrstuvwxyz0123456789';
    let suffix = '';
    for (let i = 0; i < 2; i++) {
        suffix += alphabet[Math.floor(Math.random() * alphabet.length)];
    }
    return Date.now().toString(36).slice(-5) + suffix;
}

function fail(message, res) {
    let details = '';
    if (res) {
        details = ' (status=' + res.status + ', body=' + String(res.body || '').slice(0, 300) + ')';
    }
    throw new Error(message + details);
}

function register(login, password) {
    const res = http.post(
        BASE_URL + '/api/sso/register',
        JSON.stringify({ login: login, password: password }),
        {
            headers: { 'Content-Type': 'application/json' },
            tags: { service: 'sso', action: 'seed_register' },
            responseCallback: http.expectedStatuses(204, 409),
        }
    );
    if (res.status !== 204 && res.status !== 409) {
        fail('seed: не удалось зарегистрировать ' + login, res);
    }
    return res.status;
}

export function setup() {
    const totalUsers = envInt('USERS', 300);
    if (totalUsers < 2) {
        throw new Error('seed: USERS должен быть не меньше 2');
    }

    const runId = makeRunId();
    const password = 'Lt_' + runId + '_P9!';
    const logEvery = envInt('SEED_LOG_EVERY', 10);

    const users = [];
    const sessions = [];
    const posts = [];
    const chats = [];
    const userChats = {};
    const pairs = [];

    function addChat(chat, memberLogins) {
        chats.push(chat);
        for (let m = 0; m < memberLogins.length; m++) {
            const login = memberLogins[m];
            if (!userChats[login]) {
                userChats[login] = [];
            }
            userChats[login].push(chat.id);
        }
    }

    // 1. Регистрация, логин, профили, аватары и первые посты.
    for (let i = 0; i < totalUsers; i++) {
        const login = 'lt_' + runId + '_' + (i + 1);
        register(login, password);

        const user = {
            login: login,
            password: password,
            id: '',
            nickname: nicknameFor(i),
        };
        const session = createSession(user);
        const loginRes = session.login();
        if (loginRes.status !== 200) {
            fail('seed: не удалось войти под ' + login, loginRes);
        }
        if (!user.id) {
            fail('seed: не удалось получить id пользователя ' + login + ' из JWT');
        }

        const profileRes = session.request('profile', 'seed_profile', 'PUT', '/api/profile/me', {
            body: {
                nickname: user.nickname,
                bio: bioText(),
                birth_date: '',
            },
            expectedStatuses: [200],
        });
        if (profileRes.status !== 200) {
            fail('seed: не удалось обновить профиль ' + login, profileRes);
        }

        if (i % 5 === 0) {
            const avatarRes = session.request(
                'profile',
                'seed_avatar',
                'POST',
                '/api/profile/me/photo',
                {
                    form: {
                        photo: http.file(avatarBinary, 'avatar.jpg', 'image/jpeg'),
                    },
                    expectedStatuses: [200],
                }
            );
            if (avatarRes.status !== 200) {
                fail('seed: не удалось загрузить аватар ' + login, avatarRes);
            }
        }

        const postCount = 1 + (i % 2);
        for (let p = 0; p < postCount; p++) {
            const photoIds = [];
            if ((i + p) % 3 === 0) {
                const uploadRes = session.request(
                    'media',
                    'seed_photo',
                    'POST',
                    '/api/media/uploads?purpose=post',
                    {
                        form: {
                            file: http.file(photoBinary, 'photo.png', 'image/png'),
                        },
                        expectedStatuses: [201],
                    }
                );
                if (uploadRes.status !== 201) {
                    fail('seed: не удалось загрузить фото поста для ' + login, uploadRes);
                }
                let asset = null;
                try {
                    asset = uploadRes.json();
                } catch (e) {
                    asset = null;
                }
                if (!asset || !asset.id) {
                    fail('seed: ответ media без id для ' + login, uploadRes);
                }
                photoIds.push(asset.id);
            }

            const postRes = session.request('feed', 'seed_post', 'POST', '/api/feed/posts', {
                body: { text: postText(), photo_ids: photoIds },
                expectedStatuses: [201],
            });
            if (postRes.status !== 201) {
                fail('seed: не удалось создать пост для ' + login, postRes);
            }
            const postId = parseLocationId(postRes);
            if (postId) {
                posts.push(postId);
            }
        }

        users.push(user);
        sessions.push(session);

        if (logEvery > 0 && ((i + 1) % logEvery === 0 || i + 1 === totalUsers)) {
            console.log('seed: пользователей подготовлено ' + (i + 1) + '/' + totalUsers);
        }
    }

    // 2. Подписки: у каждого пользователя 3–7 случайных подписок.
    for (let i = 0; i < totalUsers; i++) {
        const session = sessions[i];
        const followCount = Math.min(totalUsers - 1, 3 + (i % 5));
        const followed = {};
        let added = 0;
        let attempts = 0;
        while (added < followCount && attempts < followCount * 4) {
            attempts++;
            const j = (i + 1 + Math.floor(Math.random() * (totalUsers - 1))) % totalUsers;
            if (j === i || followed[j]) {
                continue;
            }
            const res = session.request(
                'feed',
                'seed_follow',
                'PUT',
                '/api/feed/users/' + users[j].id + '/subscription',
                { expectedStatuses: [204, 409] }
            );
            if (res.status !== 204 && res.status !== 409) {
                fail('seed: не удалось подписаться ' + users[i].login + ' -> ' + users[j].login, res);
            }
            followed[j] = true;
            added++;
        }
    }

    // 3. Личные чаты: непересекающиеся пары пользователей (они же пары для WS).
    for (let i = 0; i + 1 < totalUsers; i += 2) {
        const creator = users[i];
        const target = users[i + 1];
        const res = sessions[i].request('chat', 'seed_personal_chat', 'POST', '/api/chat/chats/personal', {
            body: { user_name: target.login },
            expectedStatuses: [201],
        });
        if (res.status !== 201) {
            fail('seed: не удалось создать личный чат ' + creator.login + ' / ' + target.login, res);
        }
        const chatId = parseLocationId(res);
        if (!chatId) {
            fail('seed: не удалось получить id личного чата', res);
        }
        addChat(
            { id: chatId, is_group: false, name: '', members: [creator.login, target.login] },
            [creator.login, target.login]
        );
        pairs.push({
            chat_id: chatId,
            receiver: {
                login: creator.login,
                password: creator.password,
                id: creator.id,
            },
            sender: {
                login: target.login,
                password: target.password,
                id: target.id,
            },
        });
    }

    // Если пользователей нечётное число — последний получает личный чат с первым.
    if (totalUsers % 2 === 1) {
        const creator = users[totalUsers - 1];
        const target = users[0];
        const res = sessions[totalUsers - 1].request(
            'chat',
            'seed_personal_chat',
            'POST',
            '/api/chat/chats/personal',
            { body: { user_name: target.login }, expectedStatuses: [201] }
        );
        if (res.status !== 201) {
            fail('seed: не удалось создать личный чат ' + creator.login + ' / ' + target.login, res);
        }
        const chatId = parseLocationId(res);
        if (!chatId) {
            fail('seed: не удалось получить id личного чата', res);
        }
        addChat(
            { id: chatId, is_group: false, name: '', members: [creator.login, target.login] },
            [creator.login, target.login]
        );
    }

    // 4. Групповые чаты для разнообразия и нагрузки на рассылку участникам.
    const groupCount = Math.min(3, Math.max(1, Math.floor(totalUsers / 4)));
    for (let g = 0; g < groupCount; g++) {
        const creator = users[g];
        const inviteCount = Math.min(totalUsers - 1, Math.max(2, Math.floor(totalUsers / groupCount)));
        const invitees = [];
        let step = 1;
        while (invitees.length < inviteCount && step < totalUsers * 3) {
            const idx = (g + step * 3) % totalUsers;
            step++;
            if (idx === g) {
                continue;
            }
            const login = users[idx].login;
            if (invitees.indexOf(login) === -1) {
                invitees.push(login);
            }
        }
        const groupName = 'Load group ' + runId + ' #' + (g + 1);
        const res = sessions[g].request('chat', 'seed_group_chat', 'POST', '/api/chat/chats/group', {
            body: { name: groupName, user_names: invitees },
            expectedStatuses: [201],
        });
        if (res.status !== 201) {
            fail('seed: не удалось создать групповой чат ' + groupName, res);
        }
        const chatId = parseLocationId(res);
        if (!chatId) {
            fail('seed: не удалось получить id группового чата', res);
        }
        addChat(
            { id: chatId, is_group: true, name: groupName, members: [creator.login].concat(invitees) },
            [creator.login].concat(invitees)
        );
    }

    return {
        run_id: runId,
        created_at: new Date().toISOString(),
        users: users,
        posts: posts,
        chats: chats,
        user_chats: userChats,
        pairs: pairs,
    };
}

export default function () {
    // Вся работа выполняется в setup(), здесь пустая итерация.
}

export function handleSummary(data) {
    const seedData = data.setup_data;
    if (!seedData) {
        return { stdout: 'seed: setup_data отсутствует\n' };
    }

    const lines = [];
    lines.push('=== iNet load seed ===');
    lines.push('BASE_URL: ' + BASE_URL);
    lines.push('RUN_ID: ' + seedData.run_id);
    lines.push('пользователей: ' + seedData.users.length);
    lines.push('постов: ' + seedData.posts.length);
    lines.push('чатов: ' + seedData.chats.length + ' (личных пар для WS: ' + seedData.pairs.length + ')');
    lines.push('файл пула: load/data/seed-' + seedData.run_id + '.json и load/data/latest.json');
    lines.push('');
    lines.push('Дальше (из корня репозитория, тот же BASE_URL и SEED_ID=' + seedData.run_id + '):');
    lines.push('  bash: ./load/run.sh smoke --base-url ' + BASE_URL + ' --seed-id ' + seedData.run_id);
    lines.push('        ./load/run.sh average --base-url ' + BASE_URL + ' --seed-id ' + seedData.run_id);
    lines.push('        ./load/run.sh stress --base-url ' + BASE_URL + ' --seed-id ' + seedData.run_id);
    lines.push('  PowerShell: .\\load\\run.ps1 smoke -BaseUrl ' + BASE_URL + ' -SeedId ' + seedData.run_id);
    lines.push('              (аналогично average/stress; для удалённого стенда без Prometheus добавьте --no-metrics / -NoMetrics)');
    lines.push('  Скрипты выставляют K6_PROMETHEUS_RW_TREND_STATS для p95/p99 в Grafana.');
    lines.push('');

    const json = JSON.stringify(seedData, null, 2);
    const result = {};
    result.stdout = lines.join('\n');
    result['load/data/seed-' + seedData.run_id + '.json'] = json;
    result['load/data/latest.json'] = json;
    return result;
}
