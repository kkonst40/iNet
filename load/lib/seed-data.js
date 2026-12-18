import { SharedArray } from 'k6/data';
import { env } from './config.js';

// Сценарии читают пул, созданный load/seed.js. По умолчанию берётся
// load/data/latest.json, либо seed-<SEED_ID>.json при -e SEED_ID=...
const seedId = env('SEED_ID', '');
const seedPath = seedId
    ? '../data/seed-' + seedId + '.json'
    : '../data/latest.json';

export const seed = new SharedArray('load seed pool', function () {
    let raw;
    try {
        raw = open(seedPath);
    } catch (e) {
        throw new Error(
            'Не найден seed-пул (' + seedPath + '). Сначала выполните из корня репозитория: k6 run load/seed.js'
        );
    }
    return [JSON.parse(raw)];
})[0];

if (!seed || !seed.users || seed.users.length === 0) {
    throw new Error('Seed-пул пуст или повреждён. Пересоздайте его: k6 run load/seed.js');
}
