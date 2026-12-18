// Формирует читаемый текстовый и компактный JSON-отчёт в load/results/.
// Пути в handleSummary разрешаются относительно текущего каталога, поэтому
// сценарии нужно запускать из корня репозитория (так делают load/run.sh и
// load/run.ps1).

import { BASE_URL } from './config.js';

function formatNumber(value) {
    if (typeof value !== 'number' || isNaN(value)) {
        return String(value);
    }
    if (Math.abs(value) >= 100) {
        return value.toFixed(1);
    }
    if (Math.abs(value) >= 1) {
        return value.toFixed(2);
    }
    return value.toFixed(3);
}

function formatValues(type, values) {
    values = values || {};
    const keys = Object.keys(values);
    const parts = [];

    if (type === 'rate') {
        const rate = typeof values.rate === 'number' ? values.rate : 0;
        parts.push('rate=' + (rate * 100).toFixed(2) + '%');
        if (values.passes !== undefined) {
            parts.push('ok=' + values.passes);
        }
        if (values.fails !== undefined) {
            parts.push('fail=' + values.fails);
        }
        return parts.join(' ');
    }

    if (type === 'counter') {
        if (values.count !== undefined) {
            parts.push('count=' + formatNumber(values.count));
        }
        if (values.rate !== undefined) {
            parts.push('rate=' + formatNumber(values.rate) + '/s');
        }
        return parts.join(' ');
    }

    if (type === 'gauge') {
        if (values.value !== undefined) {
            parts.push('value=' + formatNumber(values.value));
        }
        return parts.join(' ');
    }

    // trend: выводим основные статистики в стабильном порядке
    const order = ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'];
    for (let i = 0; i < order.length; i++) {
        const key = order[i];
        if (values[key] !== undefined) {
            parts.push(key + '=' + formatNumber(values[key]));
        }
    }
    for (let i = 0; i < keys.length; i++) {
        const key = keys[i];
        if (order.indexOf(key) === -1 && typeof values[key] === 'number') {
            parts.push(key + '=' + formatNumber(values[key]));
        }
    }
    return parts.join(' ');
}

function buildText(meta, metrics, thresholds) {
    const lines = [];
    lines.push('=== iNet load test: ' + meta.profile + ' ===');
    lines.push('finished_at: ' + meta.finished_at);
    if (meta.config) {
        const cfgKeys = Object.keys(meta.config);
        for (let i = 0; i < cfgKeys.length; i++) {
            lines.push(cfgKeys[i] + ': ' + meta.config[cfgKeys[i]]);
        }
    }
    lines.push('');
    lines.push('Thresholds: ' + (thresholds.ok ? 'OK' : 'FAILED'));
    if (thresholds.failed.length > 0) {
        for (let i = 0; i < thresholds.failed.length; i++) {
            lines.push('  FAILED ' + thresholds.failed[i]);
        }
    }
    lines.push('');
    lines.push('Metrics:');

    const names = Object.keys(metrics).sort();
    for (let i = 0; i < names.length; i++) {
        const name = names[i];
        const m = metrics[name];
        const valuesText = formatValues(m.type, m.values);
        let thresholdText = '';
        if (m.thresholds) {
            const tkeys = Object.keys(m.thresholds).sort();
            const parts = [];
            for (let j = 0; j < tkeys.length; j++) {
                const ok = m.thresholds[tkeys[j]] && m.thresholds[tkeys[j]].ok;
                parts.push(tkeys[j] + '=' + (ok ? 'ok' : 'FAILED'));
            }
            thresholdText = '  [' + parts.join(', ') + ']';
        }
        lines.push('  ' + name + ': ' + valuesText + thresholdText);
    }

    return lines.join('\n') + '\n';
}

export function writeSummary(data, meta) {
    const finishedAt = new Date().toISOString();
    const stamp = finishedAt.replace(/[:.]/g, '-');
    const metrics = data.metrics || {};

    const failed = [];
    const names = Object.keys(metrics);
    for (let i = 0; i < names.length; i++) {
        const m = metrics[names[i]];
        if (!m || !m.thresholds) {
            continue;
        }
        const tkeys = Object.keys(m.thresholds);
        for (let j = 0; j < tkeys.length; j++) {
            const result = m.thresholds[tkeys[j]];
            if (!result || !result.ok) {
                failed.push(names[i] + ': ' + tkeys[j]);
            }
        }
    }
    const thresholds = { ok: failed.length === 0, failed: failed };

    const config = {};
    const sourceConfig = meta.config || {};
    const configKeys = Object.keys(sourceConfig);
    for (let i = 0; i < configKeys.length; i++) {
        config[configKeys[i]] = sourceConfig[configKeys[i]];
    }
    if (config.base_url === undefined) {
        config.base_url = BASE_URL;
    }

    const enrichedMeta = {
        profile: meta.profile,
        finished_at: finishedAt,
        config: config,
    };

    const text = buildText(enrichedMeta, metrics, thresholds);
    const json = {
        scenario: meta.profile,
        finished_at: finishedAt,
        config: config,
        thresholds: thresholds,
        metrics: metrics,
    };

    const base = 'load/results/' + meta.profile + '-' + stamp;
    const result = {};
    result.stdout = text;
    result[base + '.txt'] = text;
    result[base + '.json'] = JSON.stringify(json);
    return result;
}
