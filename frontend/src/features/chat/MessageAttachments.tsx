import { useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/auth';
import type { ChatAttachment } from '../../lib/types';
import {
    attachmentFileName,
    fileExtension,
    formatFileSize,
    isImageAttachment,
    readAttachmentError,
    type MediaBlobCache,
} from './media';

interface MessageAttachmentsProps {
    attachments?: ChatAttachment[] | null;
    mediaCache: MediaBlobCache;
    selectionMode: boolean;
    onOpenLightbox: (images: ChatAttachment[], index: number) => void;
    showAttachmentStatus: (text: string, kind?: 'error') => void;
}

export function MessageAttachments({
    attachments,
    mediaCache,
    selectionMode,
    onOpenLightbox,
    showAttachmentStatus,
}: MessageAttachmentsProps) {
    const items = (Array.isArray(attachments) ? attachments : [])
        .filter(attachment => attachment && attachment.id);

    if (items.length === 0) {
        return <div className="message-attachments" hidden />;
    }

    const images = items.filter(isImageAttachment);
    const documents = items.filter(attachment => !isImageAttachment(attachment));

    return (
        <div className={`message-attachments${documents.length > 0 ? ' has-documents' : ''}`}>
            {images.length > 0 && (
                <div className={`message-image-grid attachments-${Math.min(images.length, 4)}`}>
                    {images.map((attachment, index) => (
                        <AttachmentThumb
                            key={attachment.id}
                            attachment={attachment}
                            index={index}
                            total={images.length}
                            mediaCache={mediaCache}
                            selectionMode={selectionMode}
                            onOpen={() => onOpenLightbox(images, index)}
                        />
                    ))}
                </div>
            )}

            {documents.length > 0 && (
                <div className="message-documents">
                    {documents.map(attachment => (
                        <DocumentAttachment
                            key={attachment.id}
                            attachment={attachment}
                            selectionMode={selectionMode}
                            showAttachmentStatus={showAttachmentStatus}
                        />
                    ))}
                </div>
            )}
        </div>
    );
}

interface AttachmentThumbProps {
    attachment: ChatAttachment;
    index: number;
    total: number;
    mediaCache: MediaBlobCache;
    selectionMode: boolean;
    onOpen: () => void;
}

function AttachmentThumb({
    attachment,
    index,
    total,
    mediaCache,
    selectionMode,
    onOpen,
}: AttachmentThumbProps) {
    const buttonRef = useRef<HTMLButtonElement>(null);
    const [state, setState] = useState<{
        status: 'idle' | 'loading' | 'loaded' | 'error';
        url: string | null;
    }>({ status: 'idle', url: null });

    useEffect(() => {
        let active = true;
        let observer: IntersectionObserver | null = null;
        const button = buttonRef.current;
        const mediaID = String(attachment.id);

        setState({ status: 'idle', url: null });

        const load = async () => {
            if (!active) {
                return;
            }
            setState(current => ({ ...current, status: 'loading' }));
            try {
                const url = await mediaCache.get(mediaID, 'thumb');
                if (!active) {
                    return;
                }
                setState({ status: 'loaded', url });
            } catch (error) {
                console.warn('load chat image failed', error);
                if (active) {
                    setState({ status: 'error', url: null });
                }
            }
        };

        if (!button) {
            return;
        }

        if (!('IntersectionObserver' in window)) {
            void load();
        } else {
            observer = new IntersectionObserver(entries => {
                for (const entry of entries) {
                    if (!entry.isIntersecting) {
                        continue;
                    }
                    observer?.unobserve(entry.target);
                    void load();
                }
            }, { rootMargin: '200px 0px' });
            observer.observe(button);
        }

        return () => {
            active = false;
            observer?.disconnect();
        };
    }, [attachment.id, mediaCache]);

    const classes = `message-attachment${state.status === 'loading' ? ' loading' : ''}${state.status === 'loaded' ? ' loaded' : ''}${state.status === 'error' ? ' error' : ''}`;

    return (
        <button
            type="button"
            className={classes}
            data-media-id={String(attachment.id)}
            aria-label={`Открыть фото ${index + 1} из ${total}`}
            ref={buttonRef}
            onClick={() => {
                if (!selectionMode) {
                    onOpen();
                }
            }}
        >
            <img
                alt={state.status === 'error' ? 'Фото недоступно' : 'Фото'}
                loading="lazy"
                decoding="async"
                data-media-id={String(attachment.id)}
                data-variant="thumb"
                src={state.url || undefined}
            />
        </button>
    );
}

interface DocumentAttachmentProps {
    attachment: ChatAttachment;
    selectionMode: boolean;
    showAttachmentStatus: (text: string, kind?: 'error') => void;
}

function DocumentAttachment({
    attachment,
    selectionMode,
    showAttachmentStatus,
}: DocumentAttachmentProps) {
    const [downloading, setDownloading] = useState(false);
    const fileName = attachmentFileName(attachment);

    const download = async () => {
        if (selectionMode || downloading) {
            return;
        }

        setDownloading(true);
        try {
            const response = await apiFetch(
                `/api/chat/media/${encodeURIComponent(String(attachment.id))}`,
            );
            if (!response.ok) {
                throw new Error(await readAttachmentError(response));
            }

            const blob = await response.blob();
            const url = URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = url;
            link.download = fileName;
            link.style.display = 'none';
            document.body.appendChild(link);
            link.click();
            link.remove();
            window.setTimeout(() => URL.revokeObjectURL(url), 1000);
        } catch (error) {
            console.warn('download chat file failed', error);
            showAttachmentStatus('Не удалось скачать файл.', 'error');
        } finally {
            setDownloading(false);
        }
    };

    return (
        <button
            type="button"
            className={`message-document${downloading ? ' downloading' : ''}`}
            aria-label={`Скачать файл ${fileName}`}
            title={`Скачать ${fileName}`}
            aria-busy={downloading ? true : undefined}
            onClick={() => { void download(); }}
        >
            <span className="message-document-ext">{fileExtension(fileName)}</span>
            <span className="message-document-meta">
                <span className="message-document-name">{fileName}</span>
                <span className="message-document-details">{formatFileSize(attachment.size)}</span>
            </span>
            <span className="message-document-download" aria-hidden="true">
                <svg viewBox="0 0 24 24">
                    <path d="M12 3v12m0 0l-4-4m4 4l4-4M4 21h16" />
                </svg>
            </span>
        </button>
    );
}
