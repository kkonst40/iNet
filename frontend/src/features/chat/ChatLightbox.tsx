import { useEffect, useRef, useState } from 'react';
import type { ChatAttachment } from '../../lib/types';
import type { MediaBlobCache } from './media';

interface ChatLightboxProps {
    open: boolean;
    items: ChatAttachment[];
    index: number;
    mediaCache: MediaBlobCache;
    onClose: () => void;
    onPrevious: () => void;
    onNext: () => void;
}

export function ChatLightbox({
    open,
    items,
    index,
    mediaCache,
    onClose,
    onPrevious,
    onNext,
}: ChatLightboxProps) {
    const closeRef = useRef<HTMLButtonElement>(null);
    const previousFocusRef = useRef<HTMLElement | null>(null);
    const wasOpenRef = useRef(false);
    const [imageState, setImageState] = useState<{ url: string | null; error: boolean }>({
        url: null,
        error: false,
    });

    const attachment = open ? items[index] : undefined;
    const many = items.length > 1;

    useEffect(() => {
        if (open) {
            if (!wasOpenRef.current) {
                previousFocusRef.current = document.activeElement instanceof HTMLElement
                    ? document.activeElement
                    : null;
                window.requestAnimationFrame(() => closeRef.current?.focus());
            }
            document.body.classList.add('lightbox-open');
            wasOpenRef.current = true;
            return;
        }

        if (wasOpenRef.current) {
            document.body.classList.remove('lightbox-open');
            wasOpenRef.current = false;
            const previous = previousFocusRef.current;
            previousFocusRef.current = null;
            if (previous && typeof previous.focus === 'function') {
                previous.focus();
            }
        }
    }, [open]);

    useEffect(() => () => {
        document.body.classList.remove('lightbox-open');
        const previous = previousFocusRef.current;
        previousFocusRef.current = null;
        if (wasOpenRef.current && previous && typeof previous.focus === 'function') {
            previous.focus();
        }
    }, []);

    useEffect(() => {
        if (!open) {
            return;
        }

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.preventDefault();
                onClose();
            } else if (event.key === 'ArrowLeft') {
                event.preventDefault();
                onPrevious();
            } else if (event.key === 'ArrowRight') {
                event.preventDefault();
                onNext();
            }
        };

        document.addEventListener('keydown', onKeyDown);
        return () => document.removeEventListener('keydown', onKeyDown);
    }, [open, onClose, onPrevious, onNext]);

    useEffect(() => {
        if (!open || !attachment) {
            setImageState({ url: null, error: false });
            return;
        }

        let active = true;
        const mediaID = String(attachment.id);
        setImageState({ url: null, error: false });

        mediaCache.get(mediaID, 'full').then(url => {
            if (active) {
                setImageState({ url, error: false });
            }
        }).catch(error => {
            console.warn('load full chat image failed', error);
            if (active) {
                setImageState({ url: null, error: true });
            }
        });

        return () => {
            active = false;
        };
    }, [open, attachment, mediaCache]);

    return (
        <div
            className="photo-lightbox"
            hidden={!open}
            role="dialog"
            aria-modal="true"
            aria-label="Просмотр фотографии"
            onClick={(event) => {
                if (event.target === event.currentTarget) {
                    onClose();
                }
            }}
        >
            <button
                type="button"
                className="photo-lightbox-close"
                aria-label="Закрыть"
                ref={closeRef}
                onClick={onClose}
            >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M6 6l12 12M18 6L6 18" />
                </svg>
            </button>

            <button
                type="button"
                className="photo-lightbox-nav previous"
                aria-label="Предыдущее фото"
                hidden={!many}
                onClick={onPrevious}
            >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M15 5l-7 7 7 7" />
                </svg>
            </button>

            <img
                className="photo-lightbox-image"
                src={imageState.url || undefined}
                alt={imageState.error ? 'Фото недоступно' : `Фото ${index + 1}`}
            />

            <button
                type="button"
                className="photo-lightbox-nav next"
                aria-label="Следующее фото"
                hidden={!many}
                onClick={onNext}
            >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M9 5l7 7-7 7" />
                </svg>
            </button>

            <div className="photo-lightbox-counter" aria-live="polite">
                {open ? `${index + 1} / ${items.length}` : ''}
            </div>
        </div>
    );
}
