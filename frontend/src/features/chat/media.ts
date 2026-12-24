import { apiFetch } from '../../lib/auth';
import type { ChatAttachment, UploadedAsset } from '../../lib/types';

export const MAX_ATTACHMENTS = 5;
export const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024;
export const IMAGE_TYPES = new Set(['image/jpeg', 'image/jpg', 'image/png', 'image/webp']);

const ATTACHMENT_SERVER_MESSAGES: Record<string, string> = {
    'Media not found': 'Файл не найден.',
    'File too large': 'Файл больше 10 МБ.',
    'Photo too large': 'Файл больше 10 МБ.',
    'Unsupported file type': 'Этот формат файла не поддерживается.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG и WebP.',
    'Invalid image': 'Не удалось прочитать изображение.',
    'Image dimensions exceed limits': 'Изображение слишком большое по размерам.',
    'Storage unavailable': 'Хранилище временно недоступно.',
    'Invalid request': 'Некорректный запрос.',
};

export async function readAttachmentError(response: Response): Promise<string> {
    let text = '';
    try {
        text = (await response.text()).trim();
    } catch (error) {
        console.warn('read media error body failed', error);
    }

    if (!text) {
        return `Ошибка ${response.status}`;
    }

    try {
        const data = JSON.parse(text) as { message?: string };
        const message = typeof data.message === 'string' ? data.message : text;
        return ATTACHMENT_SERVER_MESSAGES[message] || message;
    } catch {
        return ATTACHMENT_SERVER_MESSAGES[text] || text;
    }
}

export class MediaBlobCache {
    private urls = new Map<string, string>();
    private generation = 0;

    async get(mediaID: string, variant: 'thumb' | 'full'): Promise<string> {
        const key = `${mediaID}:${variant}`;
        const cached = this.urls.get(key);
        if (cached) {
            return cached;
        }

        const generation = this.generation;
        const response = await apiFetch(
            `/api/chat/media/${encodeURIComponent(mediaID)}?variant=${encodeURIComponent(variant)}`,
        );
        if (!response.ok) {
            throw new Error(await readAttachmentError(response));
        }

        const blob = await response.blob();
        const url = URL.createObjectURL(blob);

        if (generation !== this.generation) {
            URL.revokeObjectURL(url);
            throw new Error('media cache was reset');
        }

        this.urls.set(key, url);
        return url;
    }

    revokeAll(): void {
        this.generation++;
        for (const url of this.urls.values()) {
            URL.revokeObjectURL(url);
        }
        this.urls.clear();
    }
}

export async function uploadAttachmentFile(file: File): Promise<UploadedAsset> {
    const formData = new FormData();
    formData.append('file', file, file.name);

    const response = await apiFetch('/api/media/uploads?purpose=chat', {
        method: 'POST',
        body: formData,
    });

    if (!response.ok) {
        throw new Error(await readAttachmentError(response));
    }

    return await response.json() as UploadedAsset;
}

export async function deleteUploadedMedia(mediaID: string): Promise<void> {
    const response = await apiFetch(
        `/api/media/uploads/${encodeURIComponent(mediaID)}`,
        { method: 'DELETE' },
    );

    if (!response.ok && response.status !== 404) {
        throw new Error(await readAttachmentError(response));
    }
}

export function isImageAttachment(attachment: ChatAttachment): boolean {
    if (attachment.kind === 'image') {
        return true;
    }
    if (attachment.kind === 'document') {
        return false;
    }

    return typeof attachment.content_type === 'string'
        && attachment.content_type.startsWith('image/');
}

export function attachmentFileName(attachment: ChatAttachment): string {
    if (attachment.file_name) {
        return attachment.file_name;
    }

    switch (attachment.content_type) {
    case 'image/jpeg':
        return 'photo.jpg';
    case 'image/png':
        return 'photo.png';
    case 'image/webp':
        return 'photo.webp';
    default:
        return 'file';
    }
}

export function fileExtension(fileName: string): string {
    const base = String(fileName || '').split(/[\\/]/).pop() || '';
    const dot = base.lastIndexOf('.');
    const ext = dot > 0 ? base.slice(dot + 1) : '';

    return ext && ext.length <= 8 ? ext.toUpperCase() : 'FILE';
}

export function formatFileSize(bytes: number | undefined): string {
    const size = Number(bytes);
    if (!Number.isFinite(size) || size <= 0) {
        return '';
    }
    if (size < 1024) {
        return `${Math.round(size)} Б`;
    }

    const units = ['КБ', 'МБ', 'ГБ'];
    let value = size;
    let unit = -1;
    while (value >= 1024 && unit < units.length - 1) {
        value /= 1024;
        unit++;
    }

    const formatted = value >= 10
        ? String(Math.round(value))
        : value.toFixed(1).replace('.', ',');

    return `${formatted} ${units[unit]}`;
}
