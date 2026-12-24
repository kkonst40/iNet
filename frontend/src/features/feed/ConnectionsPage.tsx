import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Avatar } from '../../components/Avatar';
import { SiteNav } from '../../components/SiteNav';
import { Toast, showToast } from '../../lib/toast';
import { UserSearch } from '../../components/UserSearch';
import {
    describeError,
    getFollowers,
    getFollowing,
    getMyProfile,
    getFeedUserProfile,
} from '../../lib/api';
import { primeAvatar } from '../../lib/avatarStore';
import { getAccessToken, getUserID, getUserName } from '../../lib/auth';
import {
    displayName,
    formatCount,
    loginHandle,
    userPageURL,
} from '../../lib/format';
import { useBodyClass, useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import type { AuthProfile, FeedUserInfo, FeedUserProfile } from '../../lib/types';
import feedCss from '../../styles/feed.css?inline';
import connectionsCss from '../../styles/connections.css?inline';
import navCss from '../../styles/nav.css?inline';

const STYLES = [feedCss, connectionsCss, navCss];
const PAGE_SIZE = 20;

type ConnectionsKind = 'followers' | 'following';

const KINDS: Record<ConnectionsKind, {
    title: string;
    endText: string;
    load: (userID: string, options: { from?: string | null; count?: number }) => Promise<{ users?: FeedUserInfo[]; next_cursor?: string | null }>;
}> = {
    followers: {
        title: 'Подписчики',
        endText: 'Это все подписчики',
        load: getFollowers,
    },
    following: {
        title: 'Подписки',
        endText: 'Это все подписки',
        load: getFollowing,
    },
};

interface StatusState {
    message: string;
    error: boolean;
    retry: (() => void) | null;
}

function readTargetID(search: string): string {
    return (new URLSearchParams(search).get('id') || '').trim();
}

export function ConnectionsPage({ kind }: { kind: ConnectionsKind }) {
    usePageStyles(STYLES);
    useBodyClass('with-site-nav');
    const location = useLocation();
    const config = KINDS[kind];
    useDocumentTitle(`${config.title} — iNet`);

    const [profile, setProfile] = useState<FeedUserProfile | null>(null);
    const profileRef = useRef<FeedUserProfile | null>(null);
    const currentUserRef = useRef<AuthProfile | null>(null);
    const [users, setUsers] = useState<FeedUserInfo[]>([]);
    const usersRef = useRef<FeedUserInfo[]>([]);
    const [loading, setLoading] = useState(false);
    const loadingRef = useRef(false);
    const [exhausted, setExhausted] = useState(false);
    const exhaustedRef = useRef(false);
    const [autoLoadPaused, setAutoLoadPaused] = useState(false);
    const autoLoadPausedRef = useRef(false);
    const nextCursorRef = useRef<string | null>(null);
    const [initialError, setInitialError] = useState('');
    const initialErrorRef = useRef('');
    const [status, setStatus] = useState<StatusState | null>(null);

    const sentinelRef = useRef<HTMLDivElement>(null);
    const mountedRef = useRef(true);
    const loadConnectionsRef = useRef<(options?: { reset?: boolean }) => Promise<void>>(async () => {});

    const commitProfile = (next: FeedUserProfile | null) => {
        profileRef.current = next;
        setProfile(next);
    };

    const commitUsers = (next: FeedUserInfo[]) => {
        usersRef.current = next;
        setUsers(next);
    };

    const hideStatus = () => setStatus(null);
    const showStatus = (message: string, error: boolean, retry: (() => void) | null) => {
        setStatus({ message, error, retry });
    };

    const maybeAutoLoad = useCallback(() => {
        if (loadingRef.current || exhaustedRef.current || autoLoadPausedRef.current) {
            return;
        }

        const sentinel = sentinelRef.current;
        if (!sentinel) {
            return;
        }

        const rect = sentinel.getBoundingClientRect();
        if (rect.top <= window.innerHeight + 600) {
            void loadConnectionsRef.current();
        }
    }, []);

    const loadConnections = async ({ reset = false }: { reset?: boolean } = {}) => {
        const currentProfile = profileRef.current;
        if (loadingRef.current || !currentProfile) {
            return;
        }
        if (!reset && (exhaustedRef.current || autoLoadPausedRef.current)) {
            return;
        }

        loadingRef.current = true;
        setLoading(true);

        if (reset) {
            nextCursorRef.current = null;
            exhaustedRef.current = false;
            setExhausted(false);
            autoLoadPausedRef.current = false;
            setAutoLoadPaused(false);
            initialErrorRef.current = '';
            setInitialError('');
            commitUsers([]);
            hideStatus();
        }

        try {
            const data = await config.load(currentProfile.id, {
                from: reset ? null : nextCursorRef.current,
                count: PAGE_SIZE,
            });
            if (!mountedRef.current) {
                return;
            }

            const incoming = data && Array.isArray(data.users) ? data.users : [];
            const seen = new Set(usersRef.current.map(user => String(user.id)));
            const added: FeedUserInfo[] = [];
            incoming.forEach(user => {
                if (!user || !user.id) {
                    return;
                }
                const userID = String(user.id);
                if (!seen.has(userID)) {
                    seen.add(userID);
                    added.push(user);
                }
            });
            if (added.length > 0) {
                commitUsers([...usersRef.current, ...added]);
            }

            nextCursorRef.current = (data && data.next_cursor) || null;
            const nextExhausted = !nextCursorRef.current;
            exhaustedRef.current = nextExhausted;
            setExhausted(nextExhausted);
            initialErrorRef.current = '';
            setInitialError('');
            hideStatus();
        } catch (error) {
            if (!mountedRef.current) {
                return;
            }
            const message = describeError(error);

            if (reset) {
                initialErrorRef.current = message;
                setInitialError(message);
                showStatus(message, true, () => {
                    void loadConnectionsRef.current({ reset: true });
                });
            } else {
                autoLoadPausedRef.current = true;
                setAutoLoadPaused(true);
                showStatus(message, true, () => {
                    autoLoadPausedRef.current = false;
                    setAutoLoadPaused(false);
                    void loadConnectionsRef.current();
                });
            }

            showToast(message, 'error');
        } finally {
            if (mountedRef.current) {
                loadingRef.current = false;
                setLoading(false);
                window.requestAnimationFrame(maybeAutoLoad);
            }
        }
    };

    loadConnectionsRef.current = loadConnections;

    useEffect(() => {
        mountedRef.current = true;
        let cancelled = false;

        const init = async () => {
            try {
                const loaded = await getMyProfile();
                if (cancelled) {
                    return;
                }
                currentUserRef.current = loaded;
                primeAvatar(loaded.id, loaded.avatar_url);
            } catch (error) {
                console.warn('load current profile failed', error);
                const userID = getAccessToken() ? getUserID() : null;
                if (userID) {
                    currentUserRef.current = {
                        id: userID,
                        login: getUserName() || '',
                        nickname: '',
                    };
                }
            }

            if (cancelled) {
                return;
            }

            showStatus('Загрузка…', false, null);

            const targetID = readTargetID(location.search)
                || (currentUserRef.current && currentUserRef.current.id)
                || (getAccessToken() ? getUserID() : null);

            if (!targetID) {
                showStatus('Не удалось определить пользователя.', true, () => window.location.reload());
                return;
            }

            try {
                const loaded = await getFeedUserProfile(targetID);
                if (!loaded || !loaded.id) {
                    throw new Error('Пользователь не найден.');
                }
                if (cancelled) {
                    return;
                }
                commitProfile(loaded);
                hideStatus();
            } catch (error) {
                if (cancelled) {
                    return;
                }
                showStatus(describeError(error), true, () => window.location.reload());
                return;
            }

            await loadConnectionsRef.current({ reset: true });
        };

        void init();

        return () => {
            cancelled = true;
            mountedRef.current = false;
        };
        // Initialization is tied to this page instance (the router remounts it
        // when the kind or query string changes).
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    useEffect(() => {
        if (!('IntersectionObserver' in window)) {
            return;
        }

        const observer = new IntersectionObserver(entries => {
            if (entries.some(entry => entry.isIntersecting)) {
                maybeAutoLoad();
            }
        }, { rootMargin: '600px 0px' });

        if (sentinelRef.current) {
            observer.observe(sentinelRef.current);
        }

        return () => observer.disconnect();
    }, [maybeAutoLoad]);

    const rawTargetID = readTargetID(location.search);
    const tabQuery = rawTargetID ? `?id=${encodeURIComponent(rawTargetID)}` : '';
    const profileID = profile ? profile.id : '';
    const isSelf = Boolean(profile && profile.is_me);
    const name = profile ? displayName(profile) : '';
    const count = users.length;
    const showEmpty = Boolean(profile) && exhausted && count === 0 && !loading && !initialError;
    const showMore = !loading && !exhausted && count > 0;

    let subtitle = '';
    if (profile) {
        if (kind === 'followers') {
            subtitle = isSelf
                ? 'Люди, которые на вас подписаны.'
                : `Подписчики пользователя ${name}.`;
        } else {
            subtitle = isSelf
                ? 'Люди, на которых вы подписаны.'
                : `Подписки пользователя ${name}.`;
        }
    }

    let emptyTitle: string;
    let emptyText: string;
    if (kind === 'followers') {
        emptyTitle = isSelf ? 'У вас пока нет подписчиков' : 'Подписчиков пока нет';
        emptyText = isSelf
            ? 'Когда кто-то подпишется на вас, он появится здесь.'
            : 'Пока никто не подписался на этого пользователя.';
    } else {
        emptyTitle = isSelf ? 'Вы пока ни на кого не подписаны' : 'Подписок пока нет';
        emptyText = isSelf
            ? 'Подписки появятся здесь после того, как вы подпишетесь на кого-нибудь.'
            : 'Пользователь пока ни на кого не подписан.';
    }

    return (
        <>
            <SiteNav />

            <header className="feed-topbar">
                <div className="feed-topbar-inner">
                    <UserSearch />
                </div>
            </header>

            <main className="feed-main connections-main">
                <div
                    id="connections-status"
                    className={`feed-status${status && status.error ? ' error' : ''}`}
                    role="status"
                    hidden={!status}
                >
                    {status && (
                        <>
                            {status.message}
                            {status.retry && (
                                <button
                                    type="button"
                                    className="secondary-btn"
                                    onClick={() => {
                                        const retry = status.retry;
                                        hideStatus();
                                        if (retry) {
                                            retry();
                                        }
                                    }}
                                >
                                    Повторить
                                </button>
                            )}
                        </>
                    )}
                </div>

                <section
                    id="connections-card"
                    className="connections-card"
                    aria-labelledby="connections-title"
                    hidden={!profile}
                >
                    <header className="connections-head">
                        <div className="connections-heading">
                            <p className="connections-eyebrow">Сообщество</p>
                            <h1 id="connections-title">{config.title}</h1>
                            <p id="connections-subtitle" className="connections-subtitle">{subtitle}</p>
                        </div>
                        <Link
                            id="connections-profile-link"
                            className="secondary-btn"
                            to={profileID ? userPageURL(profileID) : '/user.html'}
                        >
                            Профиль
                        </Link>
                    </header>

                    <nav className="connections-tabs" aria-label="Подписчики и подписки">
                        <Link
                            id="followers-tab"
                            className={`connections-tab${kind === 'followers' ? ' is-active' : ''}`}
                            to={`/followers.html${tabQuery}`}
                            aria-current={kind === 'followers' ? 'page' : undefined}
                        >
                            <span>Подписчики</span>
                            <span id="followers-tab-count" className="connections-tab-count">
                                {formatCount(profile ? profile.followers_count : 0)}
                            </span>
                        </Link>
                        <Link
                            id="following-tab"
                            className={`connections-tab${kind === 'following' ? ' is-active' : ''}`}
                            to={`/following.html${tabQuery}`}
                            aria-current={kind === 'following' ? 'page' : undefined}
                        >
                            <span>Подписки</span>
                            <span id="following-tab-count" className="connections-tab-count">
                                {formatCount(profile ? profile.following_count : 0)}
                            </span>
                        </Link>
                    </nav>

                    <div id="connections-list" className="connections-list">
                        {users.map(user => {
                            const userID = String(user.id);
                            const userName = displayName(user);
                            return (
                                <Link
                                    key={userID}
                                    className="connection-row"
                                    to={userPageURL(userID)}
                                    data-user-id={userID}
                                >
                                    <Avatar
                                        userID={userID}
                                        label={userName}
                                        className="connection-avatar"
                                    />

                                    <div className="connection-body">
                                        <span className="connection-name">{userName}</span>
                                        <span className="connection-login">{loginHandle(user.login)}</span>
                                    </div>

                                    <svg className="connection-chevron" viewBox="0 0 24 24" aria-hidden="true">
                                        <path d="m9 5 7 7-7 7" />
                                    </svg>
                                </Link>
                            );
                        })}
                    </div>
                </section>

                <section id="connections-empty" className="feed-empty" hidden={!showEmpty}>
                    <div className="feed-empty-icon" aria-hidden="true">
                        <svg viewBox="0 0 24 24">
                            <circle cx="9" cy="8" r="3.2" />
                            <path d="M3.5 19c.6-3.1 2.7-4.8 5.5-4.8s4.9 1.7 5.5 4.8" />
                            <path d="M16 5.5a3 3 0 0 1 0 5.8M17.4 14.6c1.8.5 2.9 1.9 3.3 4.1" />
                        </svg>
                    </div>
                    <h2 id="connections-empty-title">{emptyTitle}</h2>
                    <p id="connections-empty-text">{emptyText}</p>
                    <Link to="/feed.html" id="connections-empty-action" className="secondary-btn">
                        Перейти в ленту
                    </Link>
                </section>

                <div className="feed-more">
                    <button
                        type="button"
                        id="load-more"
                        className="secondary-btn"
                        hidden={!showMore}
                        disabled={loading}
                        onClick={() => {
                            autoLoadPausedRef.current = false;
                            setAutoLoadPaused(false);
                            void loadConnectionsRef.current();
                        }}
                    >
                        {autoLoadPaused ? 'Повторить' : 'Показать ещё'}
                    </button>
                    <span id="connections-loading" className="feed-loading" hidden={!loading}>
                        <span className="spinner" aria-hidden="true" />
                        Загрузка…
                    </span>
                    <span
                        id="connections-end"
                        className="feed-end"
                        hidden={loading || !exhausted || count === 0}
                    >
                        {config.endText}
                    </span>
                </div>

                <div id="connections-sentinel" className="feed-sentinel" aria-hidden="true" ref={sentinelRef} />
            </main>

            <Toast />
        </>
    );
}
