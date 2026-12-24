import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { SiteNav } from '../../components/SiteNav';
import { apiFetch, refreshOnce } from '../../lib/auth';
import { avatarColor, firstLetter, todayISO } from '../../lib/format';
import { useBodyClass, useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import type { AuthProfile, ProfileDetails } from '../../lib/types';
import profileCss from '../../styles/profile.css?inline';
import navCss from '../../styles/nav.css?inline';
import { CropModal } from './CropModal';
import type { CropModalHandle } from './CropModal';

const STYLES = [profileCss, navCss];

const PHOTO_MAX_BYTES = 5 * 1024 * 1024;
const BIO_MAX_CHARS = 500;
const PHOTO_TYPES = new Set([
    'image/jpeg',
    'image/png',
    'image/webp',
    'image/gif',
]);
const LOGIN_PATTERN = /^[A-Za-z0-9_]{5,20}$/;
const PASSWORD_PATTERN = /^[A-Za-z0-9_!@#$%^&*()]{8,32}$/;

const PROFILE_SERVER_MESSAGES: Record<string, string> = {
    'Invalid image': 'Не удалось обработать изображение.',
    'Image is too large': 'Изображение слишком большое.',
    'Photo too large': 'Файл больше 5 МиБ.',
    'Unsupported photo type': 'Поддерживаются JPEG, PNG, WebP и GIF.',
    'Invalid login': 'Некорректный логин.',
    'Invalid current password': 'Неверный пароль.',
    'Invalid password': 'Пароль не соответствует требованиям.',
    'Login already taken': 'Этот логин уже занят.',
    'User not found': 'Пользователь не найден.',
    'Internal server error': 'Внутренняя ошибка сервера.',
};

type StatusKind = '' | 'success' | 'error' | 'pending';
interface Status {
    text: string;
    kind: StatusKind;
}

async function readProfileError(response: Response): Promise<string> {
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

    let message = text;
    try {
        const data = JSON.parse(text) as { message?: string };
        message = data.message || text;
    } catch {
        // SSO replies with plain text.
    }

    return PROFILE_SERVER_MESSAGES[message] || message;
}

function notifyProfileUpdated(profile: AuthProfile): void {
    window.dispatchEvent(new CustomEvent<AuthProfile>('profile:updated', { detail: profile }));
}

export function ProfileSettingsPage() {
    usePageStyles(STYLES);
    useBodyClass('with-site-nav');
    useDocumentTitle('Настройки профиля — iNet');

    const [profile, setProfile] = useState<ProfileDetails | null>(null);
    const profileRef = useRef<ProfileDetails | null>(null);
    const pendingLoginRef = useRef<string | null>(null);
    const previewURLRef = useRef<string | null>(null);

    const [previewObjectURL, setPreviewObjectURL] = useState<string | null>(null);
    const [photoBusy, setPhotoBusy] = useState(false);
    const [profileSubmitDisabled, setProfileSubmitDisabled] = useState(false);
    const [loginSubmitDisabled, setLoginSubmitDisabled] = useState(false);
    const [passwordSubmitDisabled, setPasswordSubmitDisabled] = useState(false);
    const [bioLength, setBioLength] = useState(0);
    const [failedAvatarURL, setFailedAvatarURL] = useState<string | null>(null);

    const [photoStatus, setPhotoStatus] = useState<Status>({ text: '', kind: '' });
    const [profileStatus, setProfileStatus] = useState<Status>({
        text: 'Загрузка профиля…',
        kind: 'pending',
    });
    const [loginStatus, setLoginStatus] = useState<Status>({ text: '', kind: '' });
    const [passwordStatus, setPasswordStatus] = useState<Status>({ text: '', kind: '' });

    const avatarPreviewRef = useRef<HTMLDivElement>(null);
    const choosePhotoBtnRef = useRef<HTMLButtonElement>(null);
    const photoInputRef = useRef<HTMLInputElement>(null);
    const profileFormRef = useRef<HTMLFormElement>(null);
    const profileLoginRef = useRef<HTMLInputElement>(null);
    const nicknameRef = useRef<HTMLInputElement>(null);
    const bioRef = useRef<HTMLTextAreaElement>(null);
    const birthDateRef = useRef<HTMLInputElement>(null);
    const accountLoginRef = useRef<HTMLInputElement>(null);
    const accountPasswordRef = useRef<HTMLInputElement>(null);
    const loginFormRef = useRef<HTMLFormElement>(null);
    const currentPasswordRef = useRef<HTMLInputElement>(null);
    const newPasswordRef = useRef<HTMLInputElement>(null);
    const confirmPasswordRef = useRef<HTMLInputElement>(null);
    const passwordFormRef = useRef<HTMLFormElement>(null);
    const cropModalRef = useRef<CropModalHandle>(null);

    const commitProfile = (next: ProfileDetails) => {
        profileRef.current = next;
        setProfile(next);
    };

    const updateBioCounter = (value?: string) => {
        const text = value !== undefined ? value : (bioRef.current?.value || '');
        setBioLength(Array.from(text).length);
    };

    const setPreview = (url: string | null) => {
        previewURLRef.current = url;
        setPreviewObjectURL(url);
    };

    const clearPreviewObjectURL = () => {
        if (previewURLRef.current) {
            URL.revokeObjectURL(previewURLRef.current);
        }
        previewURLRef.current = null;
        setPreviewObjectURL(null);
    };

    const applyProfile = (data: ProfileDetails) => {
        let next = { ...data };

        // After a login change Kafka updates the copy in svc-profile with a
        // small delay. Do not let a stale response overwrite the new login.
        if (pendingLoginRef.current && next.login !== pendingLoginRef.current) {
            next = { ...next, login: pendingLoginRef.current };
        } else if (pendingLoginRef.current && next.login === pendingLoginRef.current) {
            pendingLoginRef.current = null;
        }

        commitProfile(next);

        if (profileLoginRef.current) {
            profileLoginRef.current.value = next.login || '';
        }
        if (accountLoginRef.current) {
            accountLoginRef.current.value = next.login || '';
        }
        if (nicknameRef.current) {
            nicknameRef.current.value = next.nickname || '';
            nicknameRef.current.setCustomValidity('');
        }
        if (bioRef.current) {
            bioRef.current.value = next.bio || '';
        }
        if (birthDateRef.current) {
            birthDateRef.current.value = next.birth_date || '';
        }

        updateBioCounter(next.bio || '');
        notifyProfileUpdated(next);
    };

    const refreshAccessToken = async () => {
        try {
            await refreshOnce();
        } catch (error) {
            console.warn('refresh access token failed', error);
        }
    };

    useEffect(() => {
        let cancelled = false;

        const loadProfile = async () => {
            setProfileStatus({ text: 'Загрузка профиля…', kind: 'pending' });
            try {
                const response = await apiFetch('/api/profile/me');
                if (!response.ok) {
                    throw new Error(await readProfileError(response));
                }
                const data = await response.json() as ProfileDetails;
                if (cancelled) {
                    return;
                }
                applyProfile(data);
                setProfileStatus({ text: '', kind: '' });
            } catch (error) {
                if (cancelled) {
                    return;
                }
                console.warn('load profile failed', error);
                setProfileStatus({ text: 'Не удалось загрузить профиль.', kind: 'error' });
            }
        };

        void loadProfile();

        return () => {
            cancelled = true;
        };
        // Initial load only; applyProfile reads current refs.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    useEffect(() => () => {
        if (previewURLRef.current) {
            URL.revokeObjectURL(previewURLRef.current);
            previewURLRef.current = null;
        }
    }, []);

    const showPhotoPreview = (file: File) => {
        clearPreviewObjectURL();
        const url = URL.createObjectURL(file);
        setPreview(url);
    };

    const renderAvatarNow = () => {
        clearPreviewObjectURL();
    };

    const uploadPhoto = async (file: File) => {
        showPhotoPreview(file);
        setPhotoBusy(true);
        setPhotoStatus({ text: 'Загрузка фото…', kind: 'pending' });

        try {
            const formData = new FormData();
            formData.append('photo', file);

            const response = await apiFetch('/api/profile/me/photo', {
                method: 'POST',
                body: formData,
            });
            if (!response.ok) {
                throw new Error(await readProfileError(response));
            }

            const data = await response.json() as { photo_url?: string | null; avatar_url?: string | null };
            const current = profileRef.current;
            if (!current) {
                return;
            }
            const updated: ProfileDetails = {
                ...current,
                photo_url: data.photo_url,
                avatar_url: data.avatar_url,
            };
            commitProfile(updated);
            renderAvatarNow();
            setPhotoStatus({ text: 'Фото обновлено.', kind: 'success' });
            notifyProfileUpdated(updated);
        } catch (error) {
            console.warn('upload photo failed', error);
            renderAvatarNow();
            setPhotoStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось загрузить фото.',
                kind: 'error',
            });
        } finally {
            setPhotoBusy(false);
        }
    };

    const onPhotoSelected = (file: File | undefined) => {
        if (!file || !profileRef.current) {
            return;
        }

        if (file.size > PHOTO_MAX_BYTES) {
            setPhotoStatus({ text: 'Файл больше 5 МиБ.', kind: 'error' });
            return;
        }
        if (file.type && !PHOTO_TYPES.has(file.type)) {
            setPhotoStatus({ text: 'Поддерживаются JPEG, PNG, WebP и GIF.', kind: 'error' });
            return;
        }

        setPhotoStatus({ text: '', kind: '' });
        void cropModalRef.current?.open(file);
    };

    const onDeletePhoto = async () => {
        if (!profileRef.current || photoBusy) {
            return;
        }
        if (!window.confirm('Удалить фото профиля?')) {
            return;
        }

        setPhotoBusy(true);
        setPhotoStatus({ text: 'Удаление фото…', kind: 'pending' });

        try {
            const response = await apiFetch('/api/profile/me/photo', {
                method: 'DELETE',
            });
            if (!response.ok) {
                throw new Error(await readProfileError(response));
            }

            const current = profileRef.current;
            if (!current) {
                return;
            }
            const updated: ProfileDetails = {
                ...current,
                photo_url: null,
                avatar_url: null,
            };
            commitProfile(updated);
            renderAvatarNow();
            notifyProfileUpdated(updated);
            setPhotoStatus({ text: 'Фото удалено.', kind: 'success' });
        } catch (error) {
            console.warn('delete photo failed', error);
            setPhotoStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось удалить фото.',
                kind: 'error',
            });
        } finally {
            setPhotoBusy(false);
        }
    };

    const onProfileSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (!profileRef.current) {
            return;
        }

        const nicknameInput = nicknameRef.current;
        const nickname = nicknameInput ? nicknameInput.value.trim() : '';
        if (!nickname) {
            if (nicknameInput) {
                nicknameInput.setCustomValidity('Никнейм не может быть пустым.');
                nicknameInput.reportValidity();
            }
            return;
        }
        if (nicknameInput) {
            nicknameInput.setCustomValidity('');
        }

        setProfileSubmitDisabled(true);
        setProfileStatus({ text: 'Сохранение…', kind: 'pending' });

        try {
            const response = await apiFetch('/api/profile/me', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    nickname,
                    bio: bioRef.current ? bioRef.current.value.trim() : '',
                    birth_date: birthDateRef.current ? birthDateRef.current.value : '',
                }),
            });
            if (!response.ok) {
                throw new Error(await readProfileError(response));
            }

            const data = await response.json() as ProfileDetails;
            applyProfile(data);
            setProfileStatus({ text: 'Профиль сохранён.', kind: 'success' });
        } catch (error) {
            console.warn('update profile failed', error);
            setProfileStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось сохранить профиль.',
                kind: 'error',
            });
        } finally {
            setProfileSubmitDisabled(false);
        }
    };

    const onLoginSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const current = profileRef.current;
        if (!current) {
            return;
        }

        const login = accountLoginRef.current ? accountLoginRef.current.value.trim() : '';
        if (!LOGIN_PATTERN.test(login)) {
            setLoginStatus({
                text: 'Логин должен содержать 5–20 символов: латиницу, цифры и «_».',
                kind: 'error',
            });
            return;
        }
        if (login === current.login) {
            setLoginStatus({ text: 'Логин не изменился.', kind: 'pending' });
            return;
        }

        const password = accountPasswordRef.current ? accountPasswordRef.current.value : '';
        if (!password) {
            setLoginStatus({ text: 'Введите текущий пароль.', kind: 'error' });
            accountPasswordRef.current?.focus();
            return;
        }

        setLoginSubmitDisabled(true);
        setLoginStatus({ text: 'Сохранение…', kind: 'pending' });

        try {
            const response = await apiFetch('/api/sso/updatelogin', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ login, password }),
            });

            if (!response.ok) {
                const message = await readProfileError(response);
                if (response.status === 409) {
                    throw new Error('Этот логин уже занят.');
                }
                if (response.status === 403) {
                    throw new Error('Неверный пароль.');
                }
                if (response.status === 422) {
                    throw new Error('Логин не соответствует требованиям.');
                }
                throw new Error(message || 'Не удалось изменить логин.');
            }

            pendingLoginRef.current = login;
            const latest = profileRef.current || current;
            const updated: ProfileDetails = { ...latest, login };
            commitProfile(updated);
            if (profileLoginRef.current) {
                profileLoginRef.current.value = login;
            }
            if (accountLoginRef.current) {
                accountLoginRef.current.value = login;
            }
            if (accountPasswordRef.current) {
                accountPasswordRef.current.value = '';
            }
            notifyProfileUpdated(updated);

            // The access token still carries the old userName; refresh it now.
            await refreshAccessToken();
            setLoginStatus({
                text: 'Логин изменён. В других сервисах он обновится в течение нескольких секунд.',
                kind: 'success',
            });
        } catch (error) {
            console.warn('update login failed', error);
            setLoginStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось изменить логин.',
                kind: 'error',
            });
        } finally {
            setLoginSubmitDisabled(false);
        }
    };

    const onPasswordSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (!profileRef.current) {
            return;
        }

        const currentPassword = currentPasswordRef.current ? currentPasswordRef.current.value : '';
        const password = newPasswordRef.current ? newPasswordRef.current.value : '';
        const confirmation = confirmPasswordRef.current ? confirmPasswordRef.current.value : '';

        if (!currentPassword) {
            setPasswordStatus({ text: 'Введите текущий пароль.', kind: 'error' });
            currentPasswordRef.current?.focus();
            return;
        }
        if (!PASSWORD_PATTERN.test(password)) {
            setPasswordStatus({
                text: 'Пароль должен содержать 8–32 символа: латиницу, цифры и _!@#$%^&*().',
                kind: 'error',
            });
            return;
        }
        if (password !== confirmation) {
            setPasswordStatus({ text: 'Пароли не совпадают.', kind: 'error' });
            return;
        }

        setPasswordSubmitDisabled(true);
        setPasswordStatus({ text: 'Сохранение…', kind: 'pending' });

        try {
            const response = await apiFetch('/api/sso/updatepassword', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    current_password: currentPassword,
                    new_password: password,
                }),
            });

            if (!response.ok) {
                const message = await readProfileError(response);
                if (response.status === 403) {
                    throw new Error('Неверный текущий пароль.');
                }
                if (response.status === 422) {
                    throw new Error('Пароль не соответствует требованиям.');
                }
                throw new Error(message || 'Не удалось изменить пароль.');
            }

            passwordFormRef.current?.reset();
            setPasswordStatus({ text: 'Пароль изменён.', kind: 'success' });
        } catch (error) {
            console.warn('update password failed', error);
            setPasswordStatus({
                text: error instanceof Error && error.message
                    ? error.message
                    : 'Не удалось изменить пароль.',
                kind: 'error',
            });
        } finally {
            setPasswordSubmitDisabled(false);
        }
    };

    const avatarLabel = profile ? (profile.nickname || profile.login || '') : '';
    const avatarURL = previewObjectURL || (profile ? (profile.avatar_url || null) : null);
    const showAvatarImage = Boolean(avatarURL && failedAvatarURL !== avatarURL);

    return (
        <>
            <SiteNav />

            <main className="profile-main">
                <header className="settings-header">
                    <h1>Настройки профиля</h1>
                    <p>Аватар, публичные данные и безопасность аккаунта.</p>
                </header>

                <section className="profile-card avatar-card">
                    <div
                        className="profile-avatar"
                        id="avatar-preview"
                        aria-label="Аватар профиля"
                        ref={avatarPreviewRef}
                        style={profile ? { backgroundColor: avatarColor(avatarLabel) } : undefined}
                    >
                        {profile ? (
                            showAvatarImage && avatarURL ? (
                                <img
                                    src={avatarURL}
                                    alt="Аватар"
                                    onError={() => setFailedAvatarURL(avatarURL)}
                                />
                            ) : firstLetter(avatarLabel)
                        ) : '?'}
                    </div>

                    <div className="avatar-actions">
                        <button
                            type="button"
                            className="primary-btn"
                            id="choose-photo-btn"
                            ref={choosePhotoBtnRef}
                            disabled={photoBusy || !profile}
                            onClick={() => photoInputRef.current?.click()}
                        >
                            Загрузить фото
                        </button>
                        <button
                            type="button"
                            className="secondary-btn"
                            id="delete-photo-btn"
                            disabled={photoBusy || !profile || (!profile.photo_url && !profile.avatar_url)}
                            onClick={() => { void onDeletePhoto(); }}
                        >
                            Удалить фото
                        </button>
                        <input
                            type="file"
                            id="photo-input"
                            accept="image/jpeg,image/png,image/webp,image/gif"
                            hidden
                            ref={photoInputRef}
                            onChange={(event) => {
                                const file = event.currentTarget.files && event.currentTarget.files[0];
                                event.currentTarget.value = '';
                                onPhotoSelected(file || undefined);
                            }}
                        />
                    </div>

                    <p className="hint">
                        JPEG, PNG, WebP или GIF до 5 МиБ. После выбора файла можно настроить кадр и масштаб.
                        Квадратный аватар 256×256 создаётся автоматически.
                    </p>
                    <div
                        className={`status${photoStatus.kind ? ` ${photoStatus.kind}` : ''}`}
                        id="photo-status"
                        role="status"
                    >
                        {photoStatus.text}
                    </div>
                </section>

                <section className="profile-card">
                    <h2>Публичный профиль</h2>

                    <form
                        id="profile-form"
                        ref={profileFormRef}
                        onSubmit={(event) => { void onProfileSubmit(event); }}
                    >
                        <div className="form-row">
                            <label htmlFor="profile-login">Логин</label>
                            <input type="text" id="profile-login" ref={profileLoginRef} disabled />
                            <p className="hint">Логин меняется в блоке «Аккаунт».</p>
                        </div>

                        <div className="form-row">
                            <label htmlFor="profile-nickname">Никнейм</label>
                            <input
                                type="text"
                                id="profile-nickname"
                                required
                                maxLength={64}
                                autoComplete="nickname"
                                ref={nicknameRef}
                                onInput={(event) => event.currentTarget.setCustomValidity('')}
                            />
                            <div className="field-meta">
                                <span>Отображаемое имя, не уникальное.</span>
                            </div>
                        </div>

                        <div className="form-row">
                            <label htmlFor="profile-bio">О себе</label>
                            <textarea
                                id="profile-bio"
                                maxLength={BIO_MAX_CHARS}
                                ref={bioRef}
                                onInput={(event) => updateBioCounter(event.currentTarget.value)}
                            />
                            <div className="field-meta">
                                <span></span>
                                <span className="counter" id="bio-counter">{`${bioLength} / ${BIO_MAX_CHARS}`}</span>
                            </div>
                        </div>

                        <div className="form-row">
                            <label htmlFor="profile-birth-date">Дата рождения</label>
                            <input
                                type="date"
                                id="profile-birth-date"
                                min="1900-01-01"
                                max={todayISO()}
                                ref={birthDateRef}
                            />
                        </div>

                        <div className="form-actions">
                            <button
                                type="submit"
                                className="primary-btn"
                                id="profile-submit"
                                disabled={profileSubmitDisabled}
                            >
                                Сохранить
                            </button>
                            <span
                                className={`status${profileStatus.kind ? ` ${profileStatus.kind}` : ''}`}
                                id="profile-status"
                                role="status"
                            >
                                {profileStatus.text}
                            </span>
                        </div>
                    </form>
                </section>

                <section className="profile-card account-card">
                    <div className="account-section">
                        <h2>Логин</h2>

                        <form
                            id="login-form"
                            ref={loginFormRef}
                            onSubmit={(event) => { void onLoginSubmit(event); }}
                        >
                            <div className="form-row">
                                <label htmlFor="account-login">Новый логин</label>
                                <input
                                    type="text"
                                    id="account-login"
                                    required
                                    minLength={5}
                                    maxLength={20}
                                    pattern="[A-Za-z0-9_]{5,20}"
                                    autoComplete="username"
                                    ref={accountLoginRef}
                                />
                                <p className="hint">От 5 до 20 символов: латиница, цифры и «_».</p>
                            </div>

                            <div className="form-row">
                                <label htmlFor="account-login-password">Текущий пароль</label>
                                <input
                                    type="password"
                                    id="account-login-password"
                                    required
                                    minLength={8}
                                    maxLength={32}
                                    autoComplete="current-password"
                                    ref={accountPasswordRef}
                                />
                                <p className="hint">Нужен для подтверждения смены логина.</p>
                            </div>

                            <div className="form-actions">
                                <button
                                    type="submit"
                                    className="primary-btn"
                                    id="login-submit"
                                    disabled={loginSubmitDisabled}
                                >
                                    Изменить логин
                                </button>
                                <span
                                    className={`status${loginStatus.kind ? ` ${loginStatus.kind}` : ''}`}
                                    id="login-status"
                                    role="status"
                                >
                                    {loginStatus.text}
                                </span>
                            </div>
                        </form>
                    </div>

                    <div className="account-section">
                        <h2>Пароль</h2>

                        <form
                            id="password-form"
                            ref={passwordFormRef}
                            onSubmit={(event) => { void onPasswordSubmit(event); }}
                        >
                            <div className="form-row">
                                <label htmlFor="current-password">Текущий пароль</label>
                                <input
                                    type="password"
                                    id="current-password"
                                    required
                                    minLength={8}
                                    maxLength={32}
                                    autoComplete="current-password"
                                    ref={currentPasswordRef}
                                />
                                <p className="hint">Нужен для подтверждения смены пароля.</p>
                            </div>

                            <div className="form-row">
                                <label htmlFor="new-password">Новый пароль</label>
                                <input
                                    type="password"
                                    id="new-password"
                                    required
                                    minLength={8}
                                    maxLength={32}
                                    autoComplete="new-password"
                                    ref={newPasswordRef}
                                />
                            </div>

                            <div className="form-row">
                                <label htmlFor="confirm-password">Повторите пароль</label>
                                <input
                                    type="password"
                                    id="confirm-password"
                                    required
                                    minLength={8}
                                    maxLength={32}
                                    autoComplete="new-password"
                                    ref={confirmPasswordRef}
                                />
                            </div>

                            <p className="hint">
                                От 8 до 32 символов: латиница, цифры и _!@#$%^&amp;*().
                            </p>

                            <div className="form-actions">
                                <button
                                    type="submit"
                                    className="primary-btn"
                                    id="password-submit"
                                    disabled={passwordSubmitDisabled}
                                >
                                    Изменить пароль
                                </button>
                                <span
                                    className={`status${passwordStatus.kind ? ` ${passwordStatus.kind}` : ''}`}
                                    id="password-status"
                                    role="status"
                                >
                                    {passwordStatus.text}
                                </span>
                            </div>
                        </form>
                    </div>
                </section>
            </main>

            <CropModal
                ref={cropModalRef}
                onApply={uploadPhoto}
                onOpenError={(message) => setPhotoStatus({ text: message, kind: 'error' })}
            />
        </>
    );
}
