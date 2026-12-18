import { sleep } from 'k6';
import { env, envFloat, envInt } from '../lib/config.js';
import { seed } from '../lib/seed-data.js';
import { createUserAgent } from '../lib/flow.js';
import { createSession } from '../lib/auth.js';
import { runPairSession } from '../lib/ws.js';
import { sampleThinkSeconds } from '../lib/behavior.js';
import { writeSummary } from '../lib/report.js';

// Максимальная нагрузка: ступенчатый ramp-up до MAX_VUS с урезанными паузами,
// чтобы найти потолок стека по p95/ошибкам. Без abort по thresholds: отчёт и
// графики показывают, где начинается деградация.
// Запуск из корня репозитория:
//   k6 run -o experimental-prometheus-rw load/scenarios/stress.js

const MAX_VUS = envInt('MAX_VUS', 300);
const THINK_MEAN = envFloat('THINK_MEAN', 1.5);
const WS_PAIRS = envInt('WS_PAIRS', 10);

if (seed.users.length < MAX_VUS) {
    throw new Error(
        'В seed-пуле ' + seed.users.length + ' пользователей, а MAX_VUS=' + MAX_VUS +
        '. Нужен отдельный пользователь на каждый VU: пересоздайте пул (load/run.sh seed --users ' + MAX_VUS +
        ' или load/run.ps1 seed -Users ' + MAX_VUS + ')'
    );
}
if (WS_PAIRS > seed.pairs.length) {
    throw new Error(
        'В seed-пуле ' + seed.pairs.length + ' WS-пар, а WS_PAIRS=' + WS_PAIRS +
        '. Увеличьте пул (load/run.sh seed или load/run.ps1 seed) или уменьшите WS_PAIRS'
    );
}
const WS_INTERVAL_MS = envInt('WS_INTERVAL_MS', 2000);
const WS_SESSION_MS = envInt('WS_SESSION_MS', 15000);

const RAMP1 = env('RAMP1', '1m');
const RAMP2 = env('RAMP2', '2m');
const RAMP3 = env('RAMP3', '3m');
const HOLD = env('HOLD', '3m');
const RAMP_DOWN = env('RAMP_DOWN', '1m');

const STAGE1 = Math.max(1, Math.round(MAX_VUS / 6));
const STAGE2 = Math.max(STAGE1, Math.round(MAX_VUS / 2));

const userStages = [
    { duration: RAMP1, target: STAGE1 },
    { duration: RAMP2, target: STAGE2 },
    { duration: RAMP3, target: MAX_VUS },
    { duration: HOLD, target: MAX_VUS },
    { duration: RAMP_DOWN, target: 0 },
];

const scenarios = {
    users: {
        executor: 'ramping-vus',
        startVUs: 0,
        stages: userStages,
        exec: 'userFlow',
        gracefulRampDown: '30s',
        gracefulStop: '30s',
    },
};

if (WS_PAIRS > 0) {
    if (!seed.pairs || seed.pairs.length === 0) {
        throw new Error('В seed-пуле нет пар для WebSocket; пересоздайте пул через k6 run load/seed.js');
    }
    const wsStages = [];
    for (let i = 0; i < userStages.length; i++) {
        const target = userStages[i].target;
        wsStages.push({
            duration: userStages[i].duration,
            target: target === 0 ? 0 : Math.max(1, Math.round((WS_PAIRS * target) / MAX_VUS)),
        });
    }
    scenarios.ws_pairs = {
        executor: 'ramping-vus',
        startVUs: 0,
        stages: wsStages,
        exec: 'wsPairs',
        gracefulRampDown: '30s',
        gracefulStop: '30s',
    };
}

export const options = {
    scenarios: scenarios,
    tags: { load_profile: 'stress' },
};

let agent = null;
let wsState = null;

export function userFlow() {
    if (agent === null) {
        const user = seed.users[(__VU - 1) % seed.users.length];
        agent = createUserAgent(seed, user, { profile: 'stress' });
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
            receiver: createSession(pair.receiver, { tags: { load_profile: 'stress' } }),
            sender: createSession(pair.sender, { tags: { load_profile: 'stress' } }),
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
        profile: 'stress',
        config: {
            max_vus: MAX_VUS,
            stage1_vus: STAGE1,
            stage2_vus: STAGE2,
            ramp1: RAMP1,
            ramp2: RAMP2,
            ramp3: RAMP3,
            hold: HOLD,
            ramp_down: RAMP_DOWN,
            think_mean_s: THINK_MEAN,
            ws_pairs: WS_PAIRS,
            ws_interval_ms: WS_INTERVAL_MS,
            ws_session_ms: WS_SESSION_MS,
            seed_run_id: seed.run_id,
        },
    });
}
