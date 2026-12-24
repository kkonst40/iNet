import { Fragment, useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { apiFetch, getUserID, getUserName, logout } from '../lib/auth';
import { firstLetter, seedColor } from '../lib/format';
import type { AuthProfile } from '../lib/types';

const ICONS = {
    chats: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
        </svg>
    ),
    feed: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 5h16v14H4z" />
            <path d="M8 9h8M8 13h5" />
        </svg>
    ),
    profile: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="8" r="3.2" />
            <path d="M5 20c.7-3.5 3.2-5.3 7-5.3s6.3 1.8 7 5.3" />
        </svg>
    ),
    following: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="9" cy="8" r="3" />
            <path d="M3.5 19c.6-3.1 2.6-4.8 5.5-4.8 1.5 0 2.8.5 3.7 1.4" />
            <path d="m15 16 2 2 4-4" />
        </svg>
    ),
    followers: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="9" cy="8" r="3" />
            <path d="M3.5 19c.6-3.1 2.6-4.8 5.5-4.8s4.9 1.7 5.5 4.8" />
            <circle cx="17" cy="8.5" r="2.4" />
            <path d="M16 14.2c2.4.3 3.8 1.8 4.3 4.3" />
        </svg>
    ),
    settings: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
            <circle cx="15" cy="7" r="2" />
            <circle cx="9" cy="17" r="2" />
        </svg>
    ),
    logout: (
        <svg className="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M10 5H6v14h4" />
            <path d="m14 8 4 4-4 4M18 12H9" />
        </svg>
    ),
};

type NavKey = keyof typeof NAV_ICONS;
type IconKey = keyof typeof ICONS;

const NAV_ICONS: Record<string, IconKey> = {
    chats: 'chats',
    feed: 'feed',
    profile: 'profile',
    following: 'following',
    followers: 'followers',
    settings: 'settings',
};

const NAV_SECTIONS: Array<Array<{ key: NavKey; href: string; label: string }>> = [
    [
        { key: 'chats', href: '/chat.html', label: 'Чаты' },
        { key: 'feed', href: '/feed.html', label: 'Лента' },
    ],
    [
        { key: 'profile', href: '/user.html', label: 'Мой профиль' },
        { key: 'following', href: '/following.html', label: 'Подписки' },
        { key: 'followers', href: '/followers.html', label: 'Подписчики' },
        { key: 'settings', href: '/profile.html', label: 'Настройки профиля' },
    ],
];

const PAGE_KEYS: Record<string, string> = {
    '/chat.html': 'chats',
    '/feed.html': 'feed',
    '/user.html': 'profile',
    '/following.html': 'following',
    '/followers.html': 'followers',
    '/profile.html': 'settings',
};

interface Identity {
    id?: string | null;
    login?: string | null;
    nickname?: string | null;
    avatar_url?: string | null;
}

function NavAvatar({ identity }: { identity: Identity }) {
    const login = identity.login || '';
    const name = identity.nickname || login || 'Профиль';
    const initial = firstLetter(name);
    const seed = String(identity.id || login || name);
    const url = identity.avatar_url || null;
    const [failedURL, setFailedURL] = useState<string | null>(null);
    const showImage = Boolean(url && failedURL !== url);

    return (
        <span
            className="site-nav-avatar"
            aria-hidden="true"
            title={name}
            style={{ backgroundColor: seedColor(seed, 48, 47) }}
        >
            {showImage && url ? (
                <img
                    src={url}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    draggable={false}
                    onError={() => setFailedURL(url)}
                />
            ) : initial}
        </span>
    );
}

export function SiteNav() {
    const location = useLocation();
    const [profile, setProfile] = useState<AuthProfile | null>(null);
    const [identity, setIdentity] = useState<Identity>(() => ({
        id: getUserID(),
        login: getUserName(),
    }));

    useEffect(() => {
        const onProfileUpdated = (event: Event) => {
            const detail = (event as CustomEvent<AuthProfile>).detail;
            if (detail && detail.id) {
                setProfile(detail);
                setIdentity({
                    id: detail.id,
                    login: detail.login || '',
                    nickname: detail.nickname || '',
                    avatar_url: detail.avatar_url || null,
                });
            }
        };

        window.addEventListener('profile:updated', onProfileUpdated);
        return () => {
            window.removeEventListener('profile:updated', onProfileUpdated);
        };
    }, []);

    useEffect(() => {
        let cancelled = false;

        const loadProfile = async () => {
            try {
                const response = await apiFetch('/api/profile/me');
                if (!response.ok) {
                    return;
                }

                const loaded = await response.json() as AuthProfile;
                if (!cancelled && loaded && loaded.id) {
                    setProfile(loaded);
                    setIdentity({
                        id: loaded.id,
                        login: loaded.login || '',
                        nickname: loaded.nickname || '',
                        avatar_url: loaded.avatar_url || null,
                    });
                }
            } catch (error) {
                console.warn('site nav: current profile load failed', error);
            }
        };

        void loadProfile();
        return () => {
            cancelled = true;
        };
    }, []);

    const login = identity.login || '';
    const name = identity.nickname || login || 'Профиль';
    const userHref = identity.id
        ? `/user.html?id=${encodeURIComponent(identity.id)}`
        : '/user.html';

    const pageKey = PAGE_KEYS[location.pathname] || '';
    const targetID = new URLSearchParams(location.search).get('id');
    let activeKey = pageKey;

    if (targetID && profile && profile.id
        && ['profile', 'following', 'followers'].includes(activeKey)
        && targetID !== String(profile.id)) {
        activeKey = '';
    }

    const handleLogout = async () => {
        if (!window.confirm('Выйти из аккаунта?')) {
            return;
        }

        try {
            await logout(localStorage.getItem('device_id'));
        } catch (error) {
            console.warn('logout failed', error);
        }

        window.location.href = '/login.html';
    };

    return (
        <aside className="site-nav" aria-label="Навигация сайта">
            <Link className="site-nav-brand" to="/feed.html" aria-label="iNet — лента">
                <span className="site-nav-brand-mark" aria-hidden="true">i</span>
                <span className="site-nav-brand-text">Net</span>
            </Link>

            <Link
                className="site-nav-user"
                to={userHref}
                title={`Мой профиль: ${name}`}
            >
                <NavAvatar identity={identity} />
                <span className="site-nav-user-text">
                    <span className="site-nav-user-name">{name}</span>
                    <span className="site-nav-user-login">{login ? `@${login}` : ''}</span>
                </span>
            </Link>

            <nav className="site-nav-links" aria-label="Основная навигация">
                {NAV_SECTIONS.map((section, sectionIndex) => (
                    <Fragment key={sectionIndex}>
                        {sectionIndex > 0 && <div className="site-nav-divider" aria-hidden="true" />}
                        {section.map(item => {
                            const active = item.key === activeKey;
                            const href = item.key === 'profile' ? userHref : item.href;
                            return (
                                <Link
                                    key={item.key}
                                    className={`site-nav-link${active ? ' is-active' : ''}`}
                                    data-nav={item.key}
                                    to={href}
                                    title={item.label}
                                    aria-current={active ? 'page' : undefined}
                                >
                                    {ICONS[NAV_ICONS[item.key]]}
                                    <span className="site-nav-label">{item.label}</span>
                                </Link>
                            );
                        })}
                    </Fragment>
                ))}
            </nav>

            <button
                className="site-nav-logout"
                type="button"
                title="Выйти из аккаунта"
                onClick={() => { void handleLogout(); }}
            >
                {ICONS.logout}
                <span className="site-nav-label">Выйти</span>
            </button>
        </aside>
    );
}
