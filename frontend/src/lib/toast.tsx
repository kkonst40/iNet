import { useEffect, useRef, useState } from 'react';

type ToastKind = '' | 'error';

interface ToastState {
    message: string;
    kind: ToastKind;
    visible: boolean;
    id: number;
}

const listeners = new Set<(state: ToastState) => void>();
let currentToast: ToastState = { message: '', kind: '', visible: false, id: 0 };
let toastTimer: number | null = null;

export function showToast(message: string, kind: ToastKind = ''): void {
    currentToast = {
        message,
        kind,
        visible: true,
        id: currentToast.id + 1,
    };
    listeners.forEach(listener => listener(currentToast));

    if (toastTimer) {
        window.clearTimeout(toastTimer);
    }

    toastTimer = window.setTimeout(() => {
        currentToast = { ...currentToast, visible: false };
        listeners.forEach(listener => listener(currentToast));
        toastTimer = null;
    }, 3200);
}

export function Toast() {
    const [toast, setToast] = useState<ToastState>(currentToast);

    useEffect(() => {
        listeners.add(setToast);
        return () => {
            listeners.delete(setToast);
        };
    }, []);

    const className = `toast${toast.visible ? ' visible' : ''}${toast.kind ? ` ${toast.kind}` : ''}`;
    return (
        <div id="toast" className={className} role="status" aria-live="polite">
            {toast.message}
        </div>
    );
}

export function useStatusTimer(): {
    status: { text: string; kind: '' | 'success' | 'error' | 'pending' };
    setStatus: (text: string, kind?: '' | 'success' | 'error' | 'pending') => void;
} {
    const [status, setStatusState] = useState<{ text: string; kind: '' | 'success' | 'error' | 'pending' }>({
        text: '',
        kind: '',
    });
    const timerRef = useRef<number | null>(null);

    const setStatus = (text: string, kind: '' | 'success' | 'error' | 'pending' = '') => {
        if (timerRef.current) {
            window.clearTimeout(timerRef.current);
            timerRef.current = null;
        }
        setStatusState({ text, kind });
        if (kind === 'success') {
            timerRef.current = window.setTimeout(() => {
                setStatusState({ text: '', kind: '' });
                timerRef.current = null;
            }, 3000);
        }
    };

    useEffect(() => () => {
        if (timerRef.current) {
            window.clearTimeout(timerRef.current);
        }
    }, []);

    return { status, setStatus };
}
