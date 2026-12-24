import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Avatar } from '../../components/Avatar';
import { PhotoLightboxProvider, usePhotoLightbox } from '../../components/PhotoLightbox';
import { SiteNav } from '../../components/SiteNav';
import { Toast, showToast } from '../../lib/toast';
import { NowProvider } from '../../lib/time';
import { UserSearch } from '../../components/UserSearch';
import {
    describeError,
    followUser,
    getFeedUserProfile,
    getMyProfile,
    getUserPosts,
    getUserProfileByLogin,
    getUserProfileDetails,
    unfollowUser,
} from '../../lib/api';
import { primeAvatar } from '../../lib/avatarStore';
import { getAccessToken, getUserID, getUserName } from '../../lib/auth';
import {
    displayName,
    formatCount,
    loginHandle,
    plural,
} from '../../lib/format';
import { useBodyClass, useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import type { AuthProfile, FeedUserProfile, Post } from '../../lib/types';
import feedCss from '../../styles/feed.css?inline';
import userCss from '../../styles/user.css?inline';
import navCss from '../../styles/nav.css?inline';
import { PostCard } from './PostCard';

const STYLES = [feedCss, userCss, navCss];
const PAGE_SIZE = 10;

interface FeedStatusState {
    message: string;
    error: boolean;
    retry: (() => void) | null;
}

interface ProfileStatusState {
    message: string;
    error: boolean;
    retry: (() => void) | null;
}

type Target = { id: string } | { login: string };

function readTarget(search: string): Target | null {
    const params = new URLSearchParams(search);
    const id = (params.get('id') || '').trim();
    if (id) {
        return { id };
    }

    const login = (params.get('login') || '').trim();
    if (login) {
        return { login };
    }

    return null;
}

function UserPageContent() {
    usePageStyles(STYLES);
    useBodyClass('with-site-nav');
    const location = useLocation();
    const { openPhotoPreview } = usePhotoLightbox();

    const [currentUser, setCurrentUser] = useState<AuthProfile | null>(null);
    const [profile, setProfile] = useState<FeedUserProfile | null>(null);
    const profileRef = useRef<FeedUserProfile | null>(null);
    const [photoURL, setPhotoURL] = useState('');
    const [profileStatus, setProfileStatus] = useState<ProfileStatusState | null>(null);
    const [followBusy, setFollowBusy] = useState(false);
    const followBusyRef = useRef(false);

    const [posts, setPosts] = useState<Post[]>([]);
    const postsRef = useRef<Post[]>([]);
    const [loading, setLoading] = useState(false);
    const loadingRef = useRef(false);
    const [exhausted, setExhausted] = useState(false);
    const exhaustedRef = useRef(false);
    const [autoLoadPaused, setAutoLoadPaused] = useState(false);
    const autoLoadPausedRef = useRef(false);
    const nextCursorRef = useRef<string | null>(null);
    const [initialError, setInitialError] = useState('');
    const initialErrorRef = useRef('');
    const [feedStarted, setFeedStarted] = useState(false);
    const [feedStatus, setFeedStatus] = useState<FeedStatusState | null>(null);

    const sentinelRef = useRef<HTMLDivElement>(null);
    const feedListRef = useRef<HTMLDivElement>(null);
    const mountedRef = useRef(true);
    const loadPostsRef = useRef<(options?: { reset?: boolean }) => Promise<void>>(async () => {});

    const name = profile ? displayName(profile) : 'Пользователь';
    useDocumentTitle(profile ? `${name} — iNet` : 'Профиль пользователя — iNet');

    const commitProfile = (next: FeedUserProfile | null) => {
        profileRef.current = next;
        setProfile(next);
    };

    const commitPosts = (updater: (previous: Post[]) => Post[]) => {
        postsRef.current = updater(postsRef.current);
        setPosts(postsRef.current);
    };

    const hideFeedStatus = () => setFeedStatus(null);

    const showFeedStatus = (message: string, error: boolean, retry: (() => void) | null) => {
        setFeedStatus({ message, error, retry });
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
            void loadPostsRef.current();
        }
    }, []);

    const loadPosts = async ({ reset = false }: { reset?: boolean } = {}) => {
        const currentProfile = profileRef.current;
        if (loadingRef.current || !currentProfile) {
            return;
        }
        if (!reset && (exhaustedRef.current || autoLoadPausedRef.current)) {
            return;
        }

        loadingRef.current = true;
        setLoading(true);
        setFeedStarted(true);

        if (reset) {
            nextCursorRef.current = null;
            exhaustedRef.current = false;
            setExhausted(false);
            autoLoadPausedRef.current = false;
            setAutoLoadPaused(false);
            initialErrorRef.current = '';
            setInitialError('');
            commitPosts(() => []);
            hideFeedStatus();
        }

        try {
            const data = await getUserPosts(currentProfile.id, {
                from: reset ? null : nextCursorRef.current,
                count: PAGE_SIZE,
            });
            if (!mountedRef.current) {
                return;
            }

            const incoming = data && Array.isArray(data.posts) ? data.posts : [];
            commitPosts(previous => {
                const seen = new Set(previous.map(post => post.id));
                const added: Post[] = [];
                incoming.forEach(post => {
                    if (!post || seen.has(post.id)) {
                        return;
                    }
                    seen.add(post.id);
                    added.push(post);
                });
                return added.length > 0 ? [...previous, ...added] : previous;
            });

            nextCursorRef.current = (data && data.next_cursor) || null;
            const nextExhausted = !nextCursorRef.current;
            exhaustedRef.current = nextExhausted;
            setExhausted(nextExhausted);
            initialErrorRef.current = '';
            setInitialError('');
            hideFeedStatus();
        } catch (error) {
            if (!mountedRef.current) {
                return;
            }
            const message = describeError(error);

            if (reset) {
                initialErrorRef.current = message;
                setInitialError(message);
                showFeedStatus(message, true, () => {
                    void loadPostsRef.current({ reset: true });
                });
            } else {
                autoLoadPausedRef.current = true;
                setAutoLoadPaused(true);
                showFeedStatus(message, true, () => {
                    autoLoadPausedRef.current = false;
                    setAutoLoadPaused(false);
                    void loadPostsRef.current();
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

    loadPostsRef.current = loadPosts;

    const loadCurrentUser = async () => {
        try {
            const loaded = await getMyProfile();
            if (!mountedRef.current) {
                return;
            }
            setCurrentUser(loaded);
            primeAvatar(loaded.id, loaded.avatar_url);
            return;
        } catch (error) {
            console.warn('load current profile failed', error);
        }

        const userID = getAccessToken() ? getUserID() : null;
        if (userID && mountedRef.current) {
            const fallback: AuthProfile = {
                id: userID,
                login: getUserName() || '',
                nickname: '',
            };
            setCurrentUser(fallback);
            primeAvatar(userID, null);
        }
    };

    const loadProfile = async (target: Target) => {
        setProfileStatus({ message: 'Загрузка профиля…', error: false, retry: null });

        try {
            const loaded = 'id' in target
                ? await getFeedUserProfile(target.id)
                : await getUserProfileByLogin(target.login);

            if (!loaded || !loaded.id) {
                throw new Error('Пользователь не найден.');
            }

            let loadedPhotoURL = '';
            try {
                const details = await getUserProfileDetails(loaded.id);
                loadedPhotoURL = details && typeof details.photo_url === 'string'
                    ? details.photo_url
                    : '';
            } catch (error) {
                console.warn('load profile photo failed', error);
            }

            if (!mountedRef.current) {
                return;
            }

            commitProfile(loaded);
            setPhotoURL(loadedPhotoURL);

            if (!('id' in target)) {
                const url = new URL(window.location.href);
                url.searchParams.delete('login');
                url.searchParams.set('id', loaded.id);
                window.history.replaceState({}, '', url);
            }

            setProfileStatus(null);
            await loadPostsRef.current({ reset: true });
        } catch (error) {
            if (!mountedRef.current) {
                return;
            }
            setProfileStatus({
                message: describeError(error),
                error: true,
                retry: () => window.location.reload(),
            });
        }
    };

    useEffect(() => {
        mountedRef.current = true;
        let cancelled = false;

        const init = async () => {
            await loadCurrentUser();
            if (cancelled) {
                return;
            }

            const target = readTarget(location.search);
            if (!target) {
                setProfileStatus({
                    message: 'Пользователь не указан. Откройте страницу из ленты или профиля.',
                    error: true,
                    retry: null,
                });
                return;
            }

            await loadProfile(target);
        };

        void init();

        return () => {
            cancelled = true;
            mountedRef.current = false;
        };
        // Initialization is tied to this page instance (the router remounts it
        // when the query string changes).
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

    const toggleFollow = async () => {
        const current = profileRef.current;
        if (!current || current.is_me || followBusyRef.current) {
            return;
        }

        const wasFollowing = Boolean(current.is_following);
        const previousFollowers = Number(current.followers_count) || 0;

        followBusyRef.current = true;
        setFollowBusy(true);
        commitProfile({
            ...current,
            is_following: !wasFollowing,
            followers_count: Math.max(0, previousFollowers + (wasFollowing ? -1 : 1)),
        });

        try {
            if (wasFollowing) {
                await unfollowUser(current.id);
                showToast('Вы отписались.');
            } else {
                await followUser(current.id);
                showToast('Вы подписались.');
            }
        } catch (error) {
            const latest = profileRef.current;
            if (latest) {
                commitProfile({
                    ...latest,
                    is_following: wasFollowing,
                    followers_count: previousFollowers,
                });
            }
            showToast(describeError(error), 'error');
        } finally {
            followBusyRef.current = false;
            setFollowBusy(false);
        }
    };

    const handlePostDeleted = (postID: string) => {
        const next = postsRef.current.filter(post => post.id !== postID);
        commitPosts(() => next);

        const current = profileRef.current;
        if (current) {
            commitProfile({
                ...current,
                posts_count: Math.max(0, (Number(current.posts_count) || 0) - 1),
            });
        }

        if (next.length === 0 && !exhaustedRef.current) {
            autoLoadPausedRef.current = false;
            setAutoLoadPaused(false);
            void loadPostsRef.current();
        }
    };

    const count = posts.length;
    const showEmpty = Boolean(profile)
        && exhausted
        && count === 0
        && !loading
        && !initialError;
    const showMore = feedStarted && !loading && !exhausted;

    const postsCount = profile ? Number(profile.posts_count) || 0 : 0;
    const followersCount = profile ? Number(profile.followers_count) || 0 : 0;
    const followingCount = profile ? Number(profile.following_count) || 0 : 0;
    const isMe = Boolean(profile && profile.is_me);
    const isFollowing = Boolean(profile && profile.is_following);
    const followersHref = profile
        ? `/followers.html?id=${encodeURIComponent(profile.id)}`
        : '/followers.html';
    const followingHref = profile
        ? `/following.html?id=${encodeURIComponent(profile.id)}`
        : '/following.html';
    const postsTotal = `${formatCount(postsCount)} ${plural(postsCount, 'пост', 'поста', 'постов')}`;

    const avatar = profile ? (
        photoURL ? (
            <button
                type="button"
                className="user-avatar-button"
                aria-label={`Открыть фото пользователя ${name}`}
                onClick={() => openPhotoPreview(photoURL, name)}
            >
                <Avatar userID={profile.id} label={name} className="user-profile-avatar" />
            </button>
        ) : (
            <Avatar userID={profile.id} label={name} className="user-profile-avatar" />
        )
    ) : (
        <div id="user-avatar-slot" className="avatar user-profile-avatar" aria-hidden="true" />
    );

    return (
        <>
            <SiteNav />

            <header className="feed-topbar">
                <div className="feed-topbar-inner">
                    <UserSearch />
                </div>
            </header>

            <main className="feed-main user-main">
                <div
                    id="profile-status"
                    className={`feed-status${profileStatus && profileStatus.error ? ' error' : ''}`}
                    role="status"
                    hidden={!profileStatus}
                >
                    {profileStatus && (
                        <>
                            {profileStatus.message}
                            {profileStatus.retry && (
                                <button
                                    type="button"
                                    className="secondary-btn"
                                    onClick={() => {
                                        const retry = profileStatus.retry;
                                        setProfileStatus(null);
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
                    id="user-profile"
                    className="user-profile-card"
                    aria-labelledby="user-name"
                    hidden={!profile}
                >
                    <div className="user-profile-top">
                        {avatar}

                        <div className="user-profile-info">
                            <div className="user-profile-name-row">
                                <h1 id="user-name">{profile ? name : 'Пользователь'}</h1>
                                <span id="user-login" className="user-profile-login">
                                    {profile ? loginHandle(profile.login) : ''}
                                </span>
                            </div>

                            <div className="user-stats" aria-label="Статистика профиля">
                                <div className="user-stat">
                                    <strong id="user-posts-count">{formatCount(postsCount)}</strong>
                                    <span id="user-posts-label">
                                        {plural(postsCount, 'пост', 'поста', 'постов')}
                                    </span>
                                </div>
                                <Link
                                    id="user-followers-link"
                                    className="user-stat"
                                    to={followersHref}
                                    title="Показать подписчиков"
                                >
                                    <strong id="user-followers-count">{formatCount(followersCount)}</strong>
                                    <span id="user-followers-label">
                                        {plural(followersCount, 'подписчик', 'подписчика', 'подписчиков')}
                                    </span>
                                </Link>
                                <Link
                                    id="user-following-link"
                                    className="user-stat"
                                    to={followingHref}
                                    title="Показать подписки"
                                >
                                    <strong id="user-following-count">{formatCount(followingCount)}</strong>
                                    <span id="user-following-label">
                                        {plural(followingCount, 'подписка', 'подписки', 'подписок')}
                                    </span>
                                </Link>
                            </div>

                            <div className="user-actions">
                                <button
                                    type="button"
                                    id="follow-btn"
                                    className={isFollowing ? 'secondary-btn' : 'primary-btn'}
                                    hidden={!profile || isMe}
                                    aria-pressed={isFollowing}
                                    disabled={followBusy}
                                    onClick={() => { void toggleFollow(); }}
                                >
                                    {isFollowing ? 'Отписаться' : 'Подписаться'}
                                </button>
                                <span id="user-self-badge" className="user-self-badge" hidden={!isMe}>
                                    Это вы
                                </span>
                                <Link
                                    to="/profile.html"
                                    id="edit-profile-link"
                                    className="secondary-btn"
                                    hidden={!isMe}
                                >
                                    Редактировать профиль
                                </Link>
                            </div>
                        </div>
                    </div>

                    <p id="user-note" className="user-note" hidden={!isMe}>
                        {isMe ? 'Это ваша публичная страница. Новые посты публикуются в ленте.' : ''}
                    </p>
                </section>

                <div id="user-posts-header" className="user-posts-header" hidden={!profile}>
                    <h2>Посты</h2>
                    <span id="user-posts-total">{postsTotal}</span>
                </div>

                <div
                    id="feed-status"
                    className={`feed-status${feedStatus && feedStatus.error ? ' error' : ''}`}
                    role="status"
                    hidden={!feedStatus}
                >
                    {feedStatus && (
                        <>
                            {feedStatus.message}
                            {feedStatus.retry && (
                                <button
                                    type="button"
                                    className="secondary-btn"
                                    onClick={() => {
                                        const retry = feedStatus.retry;
                                        hideFeedStatus();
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

                <div id="feed-list" className="feed-list" ref={feedListRef}>
                    {posts.map(post => (
                        <PostCard
                            key={post.id}
                            post={post}
                            currentUser={currentUser}
                            onDeleted={handlePostDeleted}
                        />
                    ))}
                </div>

                <section id="feed-empty" className="feed-empty" hidden={!showEmpty}>
                    <div className="feed-empty-icon" aria-hidden="true">
                        <svg viewBox="0 0 24 24">
                            <path d="M4 5h16v14H4z M8 9h8 M8 13h5" />
                        </svg>
                    </div>
                    <h2 id="feed-empty-title">{isMe ? 'У вас пока нет постов' : 'Постов пока нет'}</h2>
                    <p id="feed-empty-text">
                        {isMe
                            ? 'Опубликуйте первый пост в ленте.'
                            : 'У этого пользователя пока нет постов.'}
                    </p>
                    <Link to="/feed.html" id="feed-empty-action" className="secondary-btn" hidden={!isMe}>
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
                            void loadPostsRef.current();
                        }}
                    >
                        {autoLoadPaused ? 'Повторить' : 'Показать ещё'}
                    </button>
                    <span id="feed-loading" className="feed-loading" hidden={!loading}>
                        <span className="spinner" aria-hidden="true" />
                        Загрузка…
                    </span>
                    <span id="feed-end" className="feed-end" hidden={loading || !exhausted || count === 0}>
                        Это все посты пользователя
                    </span>
                </div>

                <div id="feed-sentinel" className="feed-sentinel" aria-hidden="true" ref={sentinelRef} />
            </main>

            <Toast />
        </>
    );
}

export function UserPage() {
    return (
        <NowProvider>
            <PhotoLightboxProvider>
                <UserPageContent />
            </PhotoLightboxProvider>
        </NowProvider>
    );
}
