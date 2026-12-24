export class ApiError extends Error {
    status: number;

    constructor(message: string, status: number) {
        super(message);
        this.name = 'ApiError';
        this.status = status;
    }
}

const SERVER_MESSAGES: Record<string, string> = {
    'Post not found': 'Пост не найден.',
    'Comment not found': 'Комментарий не найден.',
    'User not found': 'Пользователь не найден.',
    'Access denied': 'Недостаточно прав для этого действия.',
    'Internal server error': 'Внутренняя ошибка сервера.',
    'External service unavailable': 'Сервис временно недоступен.',
    'The request took too long to process': 'Сервер не успел обработать запрос.',
    'Too many requests': 'Слишком много запросов. Попробуйте позже.',
    'request validation failed': 'Проверьте введённые данные.',
    'Conflict': 'Действие уже выполнено.',
    'Media not found': 'Файл не найден.',
    'File too large': 'Файл больше 10 МБ.',
    'Photo too large': 'Фото слишком большое. Максимум 10 МБ.',
    'Unsupported file type': 'Этот формат файла не поддерживается.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG и WebP.',
    'Invalid image': 'Не удалось прочитать изображение.',
    'Image dimensions exceed limits': 'Изображение слишком большое по размерам.',
    'Storage unavailable': 'Хранилище временно недоступно.',
    'Invalid request': 'Некорректный запрос.',
};

export function describeError(error: unknown): string {
    if (error instanceof ApiError) {
        return error.message;
    }

    if (error instanceof TypeError) {
        return 'Нет соединения с сервером.';
    }

    if (error && typeof error === 'object' && 'message' in error) {
        const message = (error as { message?: unknown }).message;
        if (typeof message === 'string' && message) {
            return message;
        }
    }

    return 'Что-то пошло не так.';
}

export async function readErrorMessage(response: Response): Promise<string> {
    let text = '';
    try {
        text = await response.text();
    } catch (error) {
        console.warn('read error body failed', error);
    }

    text = text.trim();
    if (!text) {
        return `Ошибка ${response.status}`;
    }

    try {
        const data = JSON.parse(text) as { message?: unknown };
        const message = typeof data.message === 'string' ? data.message : text;
        return SERVER_MESSAGES[message] || message;
    } catch {
        return SERVER_MESSAGES[text] || text;
    }
}

export async function readRawError(response: Response): Promise<string> {
    let text = '';
    try {
        text = await response.text();
    } catch (error) {
        console.warn('read error body failed', error);
    }

    text = text.trim();
    if (!text) {
        return `Ошибка ${response.status}`;
    }

    try {
        const data = JSON.parse(text) as { message?: unknown };
        return typeof data.message === 'string' ? data.message : text;
    } catch {
        return text;
    }
}
