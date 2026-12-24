import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import authCss from '../../styles/auth.css?inline';

const STYLES = [authCss];

interface Message {
    text: string;
    color: string;
}

export function RegisterPage() {
    usePageStyles(STYLES);
    useDocumentTitle('Регистрация');
    const navigate = useNavigate();
    const [loginValue, setLoginValue] = useState('');
    const [password, setPassword] = useState('');
    const [message, setMessage] = useState<Message>({ text: '', color: '' });

    const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        const data = {
            login: loginValue,
            password,
        };

        try {
            const response = await fetch('/api/sso/register', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify(data),
            });

            if (response.ok || response.status === 204) {
                setMessage({ text: 'Успешно отправлено!', color: 'green' });
                navigate('/chat.html');
            } else {
                setMessage({ text: `Ошибка сервера: ${response.status}`, color: 'red' });
            }
        } catch (error) {
            const messageText = error instanceof Error ? error.message : String(error);
            setMessage({ text: `Ошибка соединения: ${messageText}`, color: 'red' });
        }
    };

    return (
        <form id="registrationForm" onSubmit={(event) => { void onSubmit(event); }}>
            <h2>Регистрация</h2>
            <input
                type="text"
                id="login"
                name="login"
                placeholder="Логин"
                required
                value={loginValue}
                onChange={event => setLoginValue(event.target.value)}
            />
            <input
                type="password"
                id="password"
                name="password"
                placeholder="Пароль"
                required
                value={password}
                onChange={event => setPassword(event.target.value)}
            />
            <button type="submit">Отправить</button>
            <div id="message" style={message.color ? { color: message.color } : undefined}>
                {message.text}
            </div>
            <p className="switch-page">
                Уже есть аккаунт? <Link to="/login.html">Войти</Link>
            </p>
        </form>
    );
}
