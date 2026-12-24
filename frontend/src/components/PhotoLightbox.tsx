import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { MouseEvent as ReactMouseEvent, ReactNode } from 'react';

export interface LightboxPhoto {
    url?: string;
    thumb_url?: string;
}

interface LightboxSession {
    photos: LightboxPhoto[];
    index: number;
    author: string;
}

interface LightboxApi {
    openPhotoLightbox: (photos: LightboxPhoto[], index: number, author: string) => void;
    openPhotoPreview: (url: string, label?: string) => void;
}

const LightboxContext = createContext<LightboxApi | null>(null);

export function usePhotoLightbox(): LightboxApi {
    const api = useContext(LightboxContext);
    if (!api) {
        throw new Error('PhotoLightboxProvider is missing');
    }
    return api;
}

export function PhotoLightboxProvider({ children }: { children: ReactNode }) {
    const [session, setSession] = useState<LightboxSession | null>(null);
    const closeRef = useRef<HTMLButtonElement>(null);
    const previousFocusRef = useRef<HTMLElement | null>(null);
    const isOpen = session !== null;

    const openPhotoLightbox = useCallback((photos: LightboxPhoto[], index: number, author: string) => {
        if (photos.length === 0) {
            return;
        }

        previousFocusRef.current = document.activeElement instanceof HTMLElement
            ? document.activeElement
            : null;
        setSession({ photos, index, author });
        window.requestAnimationFrame(() => closeRef.current?.focus());
    }, []);

    const openPhotoPreview = useCallback((url: string, label = 'Фото') => {
        if (!url) {
            return;
        }
        openPhotoLightbox([{ url, thumb_url: url }], 0, label);
    }, [openPhotoLightbox]);

    const close = useCallback(() => {
        setSession(null);
    }, []);

    const showPrevious = useCallback(() => {
        setSession(current => {
            if (!current || current.photos.length < 2) {
                return current;
            }
            return {
                ...current,
                index: (current.index - 1 + current.photos.length) % current.photos.length,
            };
        });
    }, []);

    const showNext = useCallback(() => {
        setSession(current => {
            if (!current || current.photos.length < 2) {
                return current;
            }
            return {
                ...current,
                index: (current.index + 1) % current.photos.length,
            };
        });
    }, []);

    useEffect(() => {
        if (!isOpen) {
            return;
        }

        document.body.classList.add('lightbox-open');
        const previousFocus = previousFocusRef.current;

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.preventDefault();
                close();
            } else if (event.key === 'ArrowLeft') {
                event.preventDefault();
                showPrevious();
            } else if (event.key === 'ArrowRight') {
                event.preventDefault();
                showNext();
            }
        };

        document.addEventListener('keydown', onKeyDown);
        return () => {
            document.removeEventListener('keydown', onKeyDown);
            document.body.classList.remove('lightbox-open');
            if (previousFocus && typeof previousFocus.focus === 'function') {
                previousFocus.focus();
            }
        };
    }, [isOpen, close, showPrevious, showNext]);

    const photo = session ? session.photos[session.index] : null;
    const many = Boolean(session && session.photos.length > 1);
    const imageURL = photo ? (photo.url || photo.thumb_url || '') : '';

    const onBackdropClick = (event: ReactMouseEvent<HTMLDivElement>) => {
        if (event.target === event.currentTarget) {
            close();
        }
    };

    return (
        <LightboxContext.Provider value={{ openPhotoLightbox, openPhotoPreview }}>
            {children}
            <div
                className="photo-lightbox"
                hidden={!isOpen}
                role="dialog"
                aria-modal="true"
                aria-label="Просмотр фотографии"
                onClick={onBackdropClick}
            >
                <button
                    type="button"
                    className="photo-lightbox-close"
                    aria-label="Закрыть"
                    ref={closeRef}
                    onClick={close}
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
                    onClick={showPrevious}
                >
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                        <path d="M15 5l-7 7 7 7" />
                    </svg>
                </button>

                {isOpen && (
                    <img
                        className="photo-lightbox-image"
                        src={imageURL}
                        alt={`Фото ${session.author}, ${session.index + 1}`}
                    />
                )}

                <button
                    type="button"
                    className="photo-lightbox-nav next"
                    aria-label="Следующее фото"
                    hidden={!many}
                    onClick={showNext}
                >
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                        <path d="M9 5l7 7-7 7" />
                    </svg>
                </button>

                <div className="photo-lightbox-counter" aria-live="polite">
                    {session ? `${session.index + 1} / ${session.photos.length}` : ''}
                </div>
            </div>
        </LightboxContext.Provider>
    );
}
