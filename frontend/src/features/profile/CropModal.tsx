import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react';
import type { PointerEvent as ReactPointerEvent } from 'react';

const CROP_CANVAS_SIZE = 640;
const CROP_OUTPUT_SIZE = 512;
const CROP_MIN_ZOOM = 1;
const CROP_MAX_ZOOM = 4;

interface CropState {
    file: File | null;
    image: HTMLImageElement | null;
    objectURL: string | null;
    baseScale: number;
    zoom: number;
    offsetX: number;
    offsetY: number;
    dragging: boolean;
    lastClientX: number;
    lastClientY: number;
    busy: boolean;
}

export interface CropModalHandle {
    open: (file: File) => Promise<void>;
}

interface CropModalProps {
    onApply: (file: File) => Promise<void> | void;
    onOpenError: (message: string) => void;
}

function clamp(value: number, min: number, max: number): number {
    return Math.min(max, Math.max(min, value));
}

function loadImage(url: string): Promise<HTMLImageElement> {
    return new Promise((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve(image);
        image.onerror = () => reject(new Error('Не удалось открыть изображение.'));
        image.src = url;
    });
}

export const CropModal = forwardRef<CropModalHandle, CropModalProps>(function CropModal(
    { onApply, onOpenError },
    ref,
) {
    const [open, setOpen] = useState(false);
    const [busy, setBusy] = useState(false);
    const [status, setStatus] = useState<{ text: string; kind: '' | 'success' | 'error' | 'pending' }>({
        text: '',
        kind: '',
    });

    const openRef = useRef(false);
    const onOpenErrorRef = useRef(onOpenError);
    onOpenErrorRef.current = onOpenError;

    const modalRef = useRef<HTMLDivElement>(null);
    const viewportRef = useRef<HTMLDivElement>(null);
    const canvasRef = useRef<HTMLCanvasElement>(null);
    const zoomRef = useRef<HTMLInputElement>(null);
    const cropRef = useRef<CropState>({
        file: null,
        image: null,
        objectURL: null,
        baseScale: 1,
        zoom: 1,
        offsetX: 0,
        offsetY: 0,
        dragging: false,
        lastClientX: 0,
        lastClientY: 0,
        busy: false,
    });

    const setCropStatus = (text: string, kind: '' | 'success' | 'error' | 'pending' = '') => {
        setStatus({ text, kind });
    };

    const resetCropState = () => {
        const crop = cropRef.current;
        if (crop.objectURL) {
            URL.revokeObjectURL(crop.objectURL);
        }

        crop.file = null;
        crop.image = null;
        crop.objectURL = null;
        crop.baseScale = 1;
        crop.zoom = 1;
        crop.offsetX = 0;
        crop.offsetY = 0;
        crop.dragging = false;
        crop.busy = false;
        viewportRef.current?.classList.remove('dragging');
    };

    const clampCropOffsets = () => {
        const crop = cropRef.current;
        if (!crop.image) {
            return;
        }

        const scale = crop.baseScale * crop.zoom;
        const width = crop.image.naturalWidth * scale;
        const height = crop.image.naturalHeight * scale;

        crop.offsetX = clamp(crop.offsetX, CROP_CANVAS_SIZE - width, 0);
        crop.offsetY = clamp(crop.offsetY, CROP_CANVAS_SIZE - height, 0);
    };

    const drawCrop = () => {
        const canvas = canvasRef.current;
        if (!canvas) {
            return;
        }
        const context = canvas.getContext('2d');
        if (!context) {
            return;
        }

        context.clearRect(0, 0, CROP_CANVAS_SIZE, CROP_CANVAS_SIZE);

        const crop = cropRef.current;
        if (!crop.image) {
            return;
        }

        const scale = crop.baseScale * crop.zoom;
        context.imageSmoothingEnabled = true;
        context.imageSmoothingQuality = 'high';
        context.drawImage(
            crop.image,
            crop.offsetX,
            crop.offsetY,
            crop.image.naturalWidth * scale,
            crop.image.naturalHeight * scale,
        );
    };

    const setCropZoom = (value: number) => {
        const crop = cropRef.current;
        if (!crop.image) {
            return;
        }

        const nextZoom = clamp(value, CROP_MIN_ZOOM, CROP_MAX_ZOOM);
        if (Math.abs(nextZoom - crop.zoom) < 0.0001) {
            if (zoomRef.current) {
                zoomRef.current.value = String(nextZoom);
            }
            return;
        }

        const center = CROP_CANVAS_SIZE / 2;
        const oldScale = crop.baseScale * crop.zoom;
        const sourceX = (center - crop.offsetX) / oldScale;
        const sourceY = (center - crop.offsetY) / oldScale;

        crop.zoom = nextZoom;
        const newScale = crop.baseScale * crop.zoom;
        crop.offsetX = center - sourceX * newScale;
        crop.offsetY = center - sourceY * newScale;
        clampCropOffsets();

        if (zoomRef.current) {
            zoomRef.current.value = String(nextZoom);
        }
        drawCrop();
    };

    const hideCropModal = () => {
        openRef.current = false;
        setOpen(false);
        setCropStatus('');
        resetCropState();
    };

    const closeCropModal = () => {
        if (cropRef.current.busy) {
            return;
        }
        hideCropModal();
    };

    const createCroppedFile = (): Promise<File> => {
        const crop = cropRef.current;
        if (!crop.image) {
            return Promise.reject(new Error('Не удалось подготовить фото.'));
        }

        const scale = crop.baseScale * crop.zoom;
        const sourceSize = CROP_CANVAS_SIZE / scale;
        const sourceX = clamp(
            -crop.offsetX / scale,
            0,
            Math.max(0, crop.image.naturalWidth - sourceSize),
        );
        const sourceY = clamp(
            -crop.offsetY / scale,
            0,
            Math.max(0, crop.image.naturalHeight - sourceSize),
        );

        const output = document.createElement('canvas');
        output.width = CROP_OUTPUT_SIZE;
        output.height = CROP_OUTPUT_SIZE;

        const context = output.getContext('2d');
        if (!context) {
            return Promise.reject(new Error('Не удалось подготовить фото.'));
        }
        context.imageSmoothingEnabled = true;
        context.imageSmoothingQuality = 'high';
        context.drawImage(
            crop.image,
            sourceX,
            sourceY,
            sourceSize,
            sourceSize,
            0,
            0,
            CROP_OUTPUT_SIZE,
            CROP_OUTPUT_SIZE,
        );

        const mime = crop.file && crop.file.type === 'image/jpeg' ? 'image/jpeg' : 'image/png';
        const quality = mime === 'image/jpeg' ? 0.92 : undefined;

        return new Promise((resolve, reject) => {
            output.toBlob(blob => {
                if (!blob) {
                    reject(new Error('Не удалось подготовить фото.'));
                    return;
                }

                const extension = mime === 'image/jpeg' ? 'jpg' : 'png';
                resolve(new File([blob], `avatar.${extension}`, { type: mime }));
            }, mime, quality);
        });
    };

    const applyCrop = async () => {
        const crop = cropRef.current;
        if (!crop.image || crop.busy) {
            return;
        }

        crop.busy = true;
        setBusy(true);
        setCropStatus('Подготовка фото…', 'pending');

        try {
            const file = await createCroppedFile();
            hideCropModal();
            await onApply(file);
        } catch (error) {
            console.warn('crop photo failed', error);
            setCropStatus(
                error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось подготовить фото.',
                'error',
            );
        } finally {
            crop.busy = false;
            setBusy(false);
        }
    };

    const openCropModal = async (file: File): Promise<void> => {
        resetCropState();

        const objectURL = URL.createObjectURL(file);
        try {
            const image = await loadImage(objectURL);

            const crop = cropRef.current;
            crop.file = file;
            crop.image = image;
            crop.objectURL = objectURL;
            crop.baseScale = Math.max(
                CROP_CANVAS_SIZE / image.naturalWidth,
                CROP_CANVAS_SIZE / image.naturalHeight,
            );
            crop.zoom = 1;
            crop.offsetX = (CROP_CANVAS_SIZE - image.naturalWidth * crop.baseScale) / 2;
            crop.offsetY = (CROP_CANVAS_SIZE - image.naturalHeight * crop.baseScale) / 2;
            clampCropOffsets();

            if (zoomRef.current) {
                zoomRef.current.value = String(CROP_MIN_ZOOM);
            }
            setCropStatus('');
            setBusy(false);
            openRef.current = true;
            setOpen(true);
            drawCrop();
        } catch (error) {
            URL.revokeObjectURL(objectURL);
            const message = error instanceof Error && error.message
                ? error.message
                : 'Не удалось открыть изображение.';
            onOpenErrorRef.current(message);
        }
    };

    useImperativeHandle(ref, () => ({
        open: openCropModal,
    }));

    useEffect(() => {
        if (!open) {
            document.body.style.overflow = '';
            return;
        }

        document.body.style.overflow = 'hidden';
        return () => {
            document.body.style.overflow = '';
        };
    }, [open]);

    useEffect(() => {
        if (!open) {
            return;
        }

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape' && openRef.current) {
                closeCropModal();
            }
        };
        document.addEventListener('keydown', onKeyDown);
        return () => document.removeEventListener('keydown', onKeyDown);
        // Event handlers read the current crop state through refs.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open]);

    useEffect(() => {
        if (!open) {
            return;
        }

        const viewport = viewportRef.current;
        if (!viewport) {
            return;
        }

        const onWheel = (event: WheelEvent) => {
            const crop = cropRef.current;
            if (!openRef.current || !crop.image || crop.busy) {
                return;
            }
            event.preventDefault();
            const factor = event.deltaY < 0 ? 1.1 : 1 / 1.1;
            setCropZoom(crop.zoom * factor);
        };

        viewport.addEventListener('wheel', onWheel, { passive: false });
        return () => viewport.removeEventListener('wheel', onWheel);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open]);

    useEffect(() => () => {
        resetCropState();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const onPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
        const crop = cropRef.current;
        if (!crop.image || crop.busy || event.button !== 0) {
            return;
        }

        crop.dragging = true;
        crop.lastClientX = event.clientX;
        crop.lastClientY = event.clientY;
        event.currentTarget.setPointerCapture(event.pointerId);
        event.currentTarget.classList.add('dragging');
        event.preventDefault();
    };

    const onPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
        const crop = cropRef.current;
        if (!crop.dragging) {
            return;
        }

        const rect = event.currentTarget.getBoundingClientRect();
        const scaleX = CROP_CANVAS_SIZE / rect.width;
        const scaleY = CROP_CANVAS_SIZE / rect.height;

        crop.offsetX += (event.clientX - crop.lastClientX) * scaleX;
        crop.offsetY += (event.clientY - crop.lastClientY) * scaleY;
        crop.lastClientX = event.clientX;
        crop.lastClientY = event.clientY;

        clampCropOffsets();
        drawCrop();
        event.preventDefault();
    };

    const endCropDrag = (event: ReactPointerEvent<HTMLDivElement>) => {
        const crop = cropRef.current;
        if (!crop.dragging) {
            return;
        }

        crop.dragging = false;
        event.currentTarget.classList.remove('dragging');
        if (event.currentTarget.hasPointerCapture(event.pointerId)) {
            event.currentTarget.releasePointerCapture(event.pointerId);
        }
    };

    return (
        <div
            className={`crop-backdrop${open ? ' active' : ''}`}
            id="crop-modal"
            aria-hidden={!open}
            ref={modalRef}
            onClick={(event) => {
                if (event.target === event.currentTarget) {
                    closeCropModal();
                }
            }}
        >
            <div className="crop-window" role="dialog" aria-modal="true" aria-labelledby="crop-title">
                <h2 id="crop-title">Кадрирование фото</h2>
                <p className="hint">Перетащите фото, чтобы выбрать кадр, и настройте масштаб.</p>

                <div
                    className="crop-viewport"
                    id="crop-viewport"
                    ref={viewportRef}
                    onPointerDown={onPointerDown}
                    onPointerMove={onPointerMove}
                    onPointerUp={endCropDrag}
                    onPointerCancel={endCropDrag}
                >
                    <canvas id="crop-canvas" width={640} height={640} ref={canvasRef} />
                    <div className="crop-guide" aria-hidden="true" />
                    <div className="crop-circle" aria-hidden="true" />
                </div>

                <div className="crop-zoom-row">
                    <label htmlFor="crop-zoom">Масштаб</label>
                    <input
                        type="range"
                        id="crop-zoom"
                        min={CROP_MIN_ZOOM}
                        max={CROP_MAX_ZOOM}
                        step="0.01"
                        defaultValue="1"
                        ref={zoomRef}
                        onInput={(event) => setCropZoom(Number(event.currentTarget.value))}
                    />
                </div>

                <div className="crop-actions">
                    <button
                        type="button"
                        className="secondary-btn"
                        id="crop-cancel"
                        disabled={busy}
                        onClick={closeCropModal}
                    >
                        Отмена
                    </button>
                    <button
                        type="button"
                        className="primary-btn"
                        id="crop-apply"
                        disabled={busy}
                        onClick={() => { void applyCrop(); }}
                    >
                        Применить
                    </button>
                </div>

                <div
                    className={`status${status.kind ? ` ${status.kind}` : ''}`}
                    id="crop-status"
                    role="status"
                >
                    {status.text}
                </div>
            </div>
        </div>
    );
});
