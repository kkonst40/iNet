import { useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { describeError, getUserProfileByLogin } from '../lib/api';

const SEARCHING_TEXT = 'Ищем…';

export function UserSearch() {
    const navigate = useNavigate();
    const [query, setQuery] = useState('');
    const [busy, setBusy] = useState(false);
    const [status, setStatus] = useState<{ text: string; error: boolean } | null>(null);
    const inputRef = useRef<HTMLInputElement>(null);

    const showStatus = (text: string, isError: boolean) => {
        setStatus({ text, error: isError });
    };

    const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (busy) {
            return;
        }

        const login = query.trim().replace(/^@+/, '');
        if (!login) {
            showStatus('Введите логин.', true);
            inputRef.current?.focus();
            return;
        }

        setBusy(true);
        showStatus(SEARCHING_TEXT, false);

        try {
            const profile = await getUserProfileByLogin(login);
            if (!profile || !profile.id) {
                showStatus('Пользователь с таким логином не найден.', true);
                inputRef.current?.focus();
                return;
            }

            navigate(`/user.html?id=${encodeURIComponent(profile.id)}`);
        } catch (error) {
            const statusCode = error && typeof error === 'object' && 'status' in error
                ? (error as { status?: number }).status
                : undefined;
            if (statusCode === 404) {
                showStatus('Пользователь с таким логином не найден.', true);
                inputRef.current?.focus();
            } else {
                showStatus(describeError(error), true);
            }
        } finally {
            setBusy(false);
        }
    };

    return (
        <form className="feed-search" role="search" noValidate onSubmit={(event) => { void onSubmit(event); }}>
            <svg className="feed-search-icon" viewBox="0 0 24 24" aria-hidden="true">
                <circle cx="11" cy="11" r="7" />
                <path d="m16.5 16.5 4 4" />
            </svg>
            <input
                className="feed-search-input"
                type="search"
                maxLength={20}
                autoComplete="off"
                placeholder="Логин"
                aria-label="Логин пользователя"
                value={query}
                disabled={busy}
                ref={inputRef}
                onChange={(event) => {
                    setQuery(event.target.value);
                    if (status && status.text !== SEARCHING_TEXT) {
                        setStatus(null);
                    }
                }}
            />
            <button type="submit" className="feed-search-btn" disabled={busy}>Найти</button>
            <div
                className={`user-search-status${status && status.error ? ' error' : ''}`}
                role="status"
                hidden={!status}
            >
                {status ? status.text : ''}
            </div>
        </form>
    );
}
