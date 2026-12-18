import { pick } from './util.js';

export { pick };

// Взвешенный выбор: entries = [{ weight: 55, value: 'feed_read' }, ...].
export function pickWeighted(entries) {
    let total = 0;
    for (let i = 0; i < entries.length; i++) {
        total += entries[i].weight;
    }
    let roll = Math.random() * total;
    for (let i = 0; i < entries.length; i++) {
        roll -= entries[i].weight;
        if (roll < 0) {
            return entries[i].value;
        }
    }
    return entries[entries.length - 1].value;
}

// Человекоподобная пауза между действиями: экспоненциальное распределение
// со средним meanSeconds, обрезанное, чтобы не было пауз в час и нулевых пауз.
export function sampleThinkSeconds(meanSeconds) {
    const mean = meanSeconds > 0 ? meanSeconds : 5;
    const u = Math.random();
    const exp = -Math.log(1 - u) * mean;
    const min = mean * 0.15;
    const max = mean * 5;
    if (exp < min) {
        return min;
    }
    if (exp > max) {
        return max;
    }
    return exp;
}
