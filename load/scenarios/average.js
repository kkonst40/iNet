import { sleep } from 'k6';
import { env, envFloat, envInt } from '../lib/config.js';
import { seed } from '../lib/seed-data.js';
import { createUserAgent } from '../lib/flow.js';
import { createSession } from '../lib/auth.js';
import { runPairSession } from '../lib/ws.js';
import { sampleThinkSeconds } from '../lib/behavior.js';
import { writeSummary } from '../lib/report.js';

// Средняя («обычная жизнь») нагрузка: типичный пользователь с человеческими
// паузами плюс несколько пар, проверяющих доставку сообщений по WebSocket.
// Запуск из корня репозитория:
//   k6 run -o experimental-prometheus-rw load/scenarios/average.js

const VUS = envInt('VUS', 25);
const DURATION = env('DURATION', '10m');
const THINK_MEAN = envFloat('THINK_MEAN', 6);
const WS_PAIRS = envInt('WS_PAIRS', 3);
const WS_INTERVAL_MS = envInt('WS_INTERVAL_MS', 4000);
const WS_SESSION_MS = envInt('WS_SESSION_MS', 20000);

if (seed.users.length < VUS) {
    throw new Error(
        'В seed-пуле ' + seed.users.length + ' пользователей, а VUS=' + VUS +
        '. Нужен отдельный пользователь на каждый VU: пересоздайте пул (load/run.sh seed --users ' + VUS +
        ' или load/run.ps1 seed -Users ' + VUS + ')'
    );
}
if (WS_PAIRS > seed.pairs.length) {
    throw new Error(
        'В seed-пуле ' + seed.pairs.length + ' WS-пар, а WS_PAIRS=' + WS_PAIRS +
        '. Увеличьте пул (load/run.sh seed или load/run.ps1 seed) или уменьшите WS_PAIRS'
    );
}

const scenarios = {
    users: {
        executor: 'constant-vus',
        vus: VUS,
        duration: DURATION,
        exec: 'userFlow',
        gracefulStop: '30s',
    },
};

if (WS_PAIRS > 0) {
    if (!seed.pairs || seed.pairs.length === 0) {
        throw new Error('В seed-пуле нет пар для WebSocket; пересоздайте пул через k6 run load/seed.js');
    }
    scenarios.ws_pairs = {
        executor: 'constant-vus',
        vus: WS_PAIRS,
        duration: DURATION,
        exec: 'wsPairs',
        gracefulStop: '30s',
    };
}

export const options = {
    scenarios: scenarios,
    thresholds: {
        http_req_failed: ['rate<0.01'],
        api_errors: ['count<5'],
        'http_req_duration{service:sso}': ['p(95)<1000'],
        'http_req_duration{service:profile}': ['p(95)<500'],
        'http_req_duration{service:feed}': ['p(95)<500'],
        'http_req_duration{service:chat}': ['p(95)<500'],
        'http_req_duration{service:media}': ['p(95)<2000'],
        ws_delivery_ms: ['p(95)<1000'],
        ws_connect_failures: ['count<5'],
    },
    tags: { load_profile: 'average' },
};

let agent = null;
let wsState = null;

export function userFlow() {
    if (agent === null) {
        const user = seed.users[(__VU - 1) % seed.users.length];
        agent = createUserAgent(seed, user, { profile: 'average' });
    }
    agent.step();
    sleep(sampleThinkSeconds(THINK_MEAN));
}

export function wsPairs() {
    if (wsState === null) {
        const pairIdx = (__VU - 1) % seed.pairs.length;
        const pair = seed.pairs[pairIdx];
        wsState = {
            pair: pair,
            receiver: createSession(pair.receiver, { tags: { load_profile: 'average' } }),
            sender: createSession(pair.sender, { tags: { load_profile: 'average' } }),
            markerPrefix: 'lt-' + seed.run_id + '-ws-' + __VU + '-' + pairIdx,
        };
    }
    runPairSession(wsState.pair, wsState.receiver, wsState.sender, {
        maxSessionMs: WS_SESSION_MS,
        sendIntervalMs: WS_INTERVAL_MS,
        markerPrefix: wsState.markerPrefix,
    });
    sleep(1);
}

export function handleSummary(data) {
    return writeSummary(data, {
        profile: 'average',
        config: {
            vus: VUS,
            duration: DURATION,
            think_mean_s: THINK_MEAN,
            ws_pairs: WS_PAIRS,
            ws_interval_ms: WS_INTERVAL_MS,
            ws_session_ms: WS_SESSION_MS,
            seed_run_id: seed.run_id,
        },
    });
}
