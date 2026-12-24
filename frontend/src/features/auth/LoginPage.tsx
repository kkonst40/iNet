import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import { login } from '../../lib/auth';
import { getDeviceId } from '../../lib/deviceId';
import authCss from '../../styles/auth.css?inline';

const STYLES = [authCss];

interface Message {
    text: string;
    color: string;
}

export function LoginPage() {
    usePageStyles(STYLES);
    useDocumentTitle('Вход');
    const navigate = useNavigate();
    const [loginValue, setLoginValue] = useState('');
    const [password, setPassword] = useState('');
    const [message, setMessage] = useState<Message>({ text: '', color: '' });

    const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        try {
            const response = await login(loginValue, password, getDeviceId());
            if (response.ok) {
                setMessage({ text: 'Успешно!', color: 'green' });
                navigate('/chat.html');
            } else if (response.status === 401) {
                setMessage({ text: 'Неверный логин или пароль', color: 'red' });
            } else {
                setMessage({ text: `Ошибка сервера: ${response.status}`, color: 'red' });
            }
        } catch (error) {
            const messageText = error instanceof Error ? error.message : String(error);
            setMessage({ text: `Ошибка соединения: ${messageText}`, color: 'red' });
        }
    };

    return (
        <form id="loginForm" onSubmit={(event) => { void onSubmit(event); }}>
            <h2>Вход</h2>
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
            <button type="submit">Войти</button>
            <div id="message" style={message.color ? { color: message.color } : undefined}>
                {message.text}
            </div>
            <p className="switch-page">
                Нет аккаунта? <Link to="/register.html">Зарегистрироваться</Link>
            </p>
        </form>
    );
}
