import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { DragEvent, FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Avatar } from '../../components/Avatar';
import { PhotoLightboxProvider } from '../../components/PhotoLightbox';
import { SiteNav } from '../../components/SiteNav';
import { Toast, showToast, useStatusTimer } from '../../lib/toast';
import { NowProvider } from '../../lib/time';
import { UserSearch } from '../../components/UserSearch';
import {
    createPost,
    deletePostPhoto,
    describeError,
    getFeed,
    getMyProfile,
    getPost,
    uploadPostPhoto,
} from '../../lib/api';
import { primeAvatar } from '../../lib/avatarStore';
import { getAccessToken, getUserID, getUserName } from '../../lib/auth';
import { displayName } from '../../lib/format';
import { useBodyClass, useDocumentTitle, usePageStyles } from '../../lib/pageChrome';
import type { AuthProfile, Post, PostPhoto } from '../../lib/types';
import feedCss from '../../styles/feed.css?inline';
import navCss from '../../styles/nav.css?inline';
import { PostCard } from './PostCard';

const STYLES = [feedCss, navCss];

const PAGE_SIZE = 10;
const MAX_POST_LENGTH = 5000;
const MAX_POST_PHOTOS = 10;
const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
const ALLOWED_PHOTO_TYPES = new Set(['image/jpeg', 'image/jpg', 'image/png', 'image/webp']);

interface ComposerPhoto {
    key: number;
    file: File;
    previewURL: string;
    status: 'uploading' | 'ready' | 'error';
    id?: string;
    url?: string;
    thumb_url?: string;
    width?: number;
    height?: number;
    error?: string;
}

interface FeedStatusState {
    message: string;
    error: boolean;
    retry: (() => void) | null;
}

export function FeedPage() {
    usePageStyles(STYLES);
    useBodyClass('with-site-nav');
    useDocumentTitle('Лента — iNet');

    const [currentUser, setCurrentUser] = useState<AuthProfile | null>(null);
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

    const [postText, setPostText] = useState('');
    const [photos, setPhotos] = useState<ComposerPhoto[]>([]);
    const photosRef = useRef<ComposerPhoto[]>([]);
    const [composerBusy, setComposerBusy] = useState(false);
    const composerBusyRef = useRef(false);
    const [dragOver, setDragOver] = useState(false);
    const { status: composerStatus, setStatus: setComposerStatus } = useStatusTimer();

    const feedListRef = useRef<HTMLDivElement>(null);
    const sentinelRef = useRef<HTMLDivElement>(null);
    const formRef = useRef<HTMLFormElement>(null);
    const postTextRef = useRef<HTMLTextAreaElement>(null);
    const photoInputRef = useRef<HTMLInputElement>(null);
    const photoSeqRef = useRef(0);
    const scrollTargetRef = useRef<string | null>(null);
    const loadFeedRef = useRef<(options?: { reset?: boolean }) => Promise<void>>(async () => {});

    const commitPosts = (updater: (previous: Post[]) => Post[]) => {
        postsRef.current = updater(postsRef.current);
        setPosts(postsRef.current);
    };

    const commitPhotos = (updater: (previous: ComposerPhoto[]) => ComposerPhoto[]) => {
        photosRef.current = updater(photosRef.current);
        setPhotos(photosRef.current);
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
            void loadFeedRef.current();
        }
    }, []);

    const loadFeed = async ({ reset = false }: { reset?: boolean } = {}) => {
        if (loadingRef.current) {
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
            const data = await getFeed({
                from: reset ? null : nextCursorRef.current,
                count: PAGE_SIZE,
            });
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
            const message = describeError(error);

            if (reset) {
                initialErrorRef.current = message;
                setInitialError(message);
                showFeedStatus(message, true, () => {
                    void loadFeedRef.current({ reset: true });
                });
            } else {
                autoLoadPausedRef.current = true;
                setAutoLoadPaused(true);
                showFeedStatus(message, true, () => {
                    autoLoadPausedRef.current = false;
                    setAutoLoadPaused(false);
                    void loadFeedRef.current();
                });
            }

            showToast(message, 'error');
        } finally {
            loadingRef.current = false;
            setLoading(false);
            window.requestAnimationFrame(maybeAutoLoad);
        }
    };

    loadFeedRef.current = loadFeed;

    const loadCurrentUser = async (): Promise<void> => {
        try {
            const loaded = await getMyProfile();
            setCurrentUser(loaded);
            primeAvatar(loaded.id, loaded.avatar_url);
            return;
        } catch (error) {
            console.warn('load current profile failed', error);
        }

        const userID = getAccessToken() ? getUserID() : null;
        if (userID) {
            const fallback: AuthProfile = {
                id: userID,
                login: getUserName() || '',
                nickname: '',
            };
            setCurrentUser(fallback);
            primeAvatar(userID, null);
        }
    };

    useEffect(() => {
        let cancelled = false;

        const init = async () => {
            await loadCurrentUser();
            if (cancelled) {
                return;
            }
            await loadFeedRef.current({ reset: true });
        };

        void init();

        return () => {
            cancelled = true;
        };
        // Initialization runs once for this page instance.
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

    useEffect(() => {
        const target = scrollTargetRef.current;
        if (!target || !feedListRef.current) {
            return;
        }

        scrollTargetRef.current = null;
        const element = Array.from(feedListRef.current.children)
            .find(child => (child as HTMLElement).dataset.postId === target);
        if (element) {
            element.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        }
    }, [posts]);

    useLayoutEffect(() => {
        autoGrowPostText();
    }, [postText]);

    useEffect(() => () => {
        photosRef.current.forEach(photo => {
            if (photo.previewURL) {
                URL.revokeObjectURL(photo.previewURL);
            }
        });
    }, []);

    function autoGrowPostText(): void {
        const textarea = postTextRef.current;
        if (!textarea) {
            return;
        }
        textarea.style.height = 'auto';
        textarea.style.height = `${Math.min(textarea.scrollHeight, 240)}px`;
    }

    const uploadPhoto = async (item: ComposerPhoto) => {
        try {
            const asset = await uploadPostPhoto(item.file);

            if (!photosRef.current.some(photo => photo.key === item.key)) {
                if (asset && asset.id) {
                    deletePostPhoto(asset.id).catch(error => {
                        console.warn('delete removed photo failed', error);
                    });
                }
                return;
            }

            commitPhotos(previous => previous.map(photo => (
                photo.key === item.key
                    ? {
                        ...photo,
                        id: asset.id,
                        url: asset.url,
                        thumb_url: asset.thumb_url,
                        width: asset.width,
                        height: asset.height,
                        status: 'ready',
                    }
                    : photo
            )));
        } catch (error) {
            if (!photosRef.current.some(photo => photo.key === item.key)) {
                return;
            }

            const message = describeError(error);
            commitPhotos(previous => previous.map(photo => (
                photo.key === item.key
                    ? { ...photo, status: 'error', error: message }
                    : photo
            )));
            setComposerStatus(message, 'error');
        }
    };

    const addPhotos = (fileList: FileList | File[] | null) => {
        const files = Array.from(fileList || []);
        if (files.length === 0) {
            return;
        }

        const freeSlots = MAX_POST_PHOTOS - photosRef.current.length;
        if (freeSlots <= 0) {
            setComposerStatus(`Можно прикрепить не более ${MAX_POST_PHOTOS} фото.`, 'error');
            return;
        }

        let accepted = 0;
        for (const file of files) {
            if (accepted >= freeSlots) {
                setComposerStatus(`Можно прикрепить не более ${MAX_POST_PHOTOS} фото.`, 'error');
                break;
            }
            if (!ALLOWED_PHOTO_TYPES.has(file.type)) {
                setComposerStatus('Поддерживаются JPEG, PNG и WebP.', 'error');
                continue;
            }
            if (file.size > MAX_PHOTO_BYTES) {
                setComposerStatus('Фото слишком большое. Максимум 10 МБ.', 'error');
                continue;
            }

            const item: ComposerPhoto = {
                key: ++photoSeqRef.current,
                file,
                previewURL: URL.createObjectURL(file),
                status: 'uploading',
            };
            commitPhotos(previous => [...previous, item]);
            accepted++;
            void uploadPhoto(item);
        }

        if (accepted > 0) {
            setComposerStatus('', '');
        }
    };

    const removePhoto = (item: ComposerPhoto) => {
        if (item.previewURL) {
            URL.revokeObjectURL(item.previewURL);
        }
        if (item.id) {
            deletePostPhoto(item.id).catch(error => {
                console.warn('delete post photo failed', error);
            });
        }

        commitPhotos(previous => previous.filter(photo => photo.key !== item.key));
        if (!photosRef.current.some(photo => photo.status === 'error')) {
            setComposerStatus('', '');
        }
    };

    const clearComposerPhotos = () => {
        photosRef.current.forEach(item => {
            if (item.previewURL) {
                URL.revokeObjectURL(item.previewURL);
            }
        });
        commitPhotos(() => []);
    };

    const readyPhotos = () => photosRef.current.filter(photo => photo.status === 'ready' && photo.id);

    const onPostSubmit = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (composerBusyRef.current) {
            return;
        }

        const text = postText.trim();
        const ready = readyPhotos();

        if (photosRef.current.some(photo => photo.status === 'uploading')) {
            setComposerStatus('Дождитесь загрузки фотографий.', '');
            return;
        }
        if (photosRef.current.some(photo => photo.status === 'error')) {
            setComposerStatus('Удалите фото с ошибкой, чтобы продолжить.', 'error');
            return;
        }
        if (!text && ready.length === 0) {
            return;
        }

        composerBusyRef.current = true;
        setComposerBusy(true);
        setComposerStatus('Публикуем…', '');

        try {
            const postID = await createPost(text, ready.map(photo => photo.id as string));
            let post: Post | null = null;

            try {
                post = await getPost(postID);
            } catch (error) {
                console.warn('load created post failed', error);
            }

            if (!post && currentUser) {
                post = {
                    id: postID,
                    author_id: currentUser.id,
                    author_login: currentUser.login || '',
                    author_nickname: displayName(currentUser),
                    text,
                    created_at: new Date().toISOString(),
                    likes_count: 0,
                    comments_count: 0,
                    liked_by_me: false,
                    photos: ready.map((photo, position): PostPhoto => ({
                        id: photo.id || '',
                        url: photo.url || '',
                        thumb_url: photo.thumb_url,
                        width: photo.width,
                        height: photo.height,
                        position,
                    })),
                };
            }

            if (post) {
                if (initialErrorRef.current) {
                    initialErrorRef.current = '';
                    setInitialError('');
                    hideFeedStatus();
                }

                const exists = postsRef.current.some(item => item.id === post.id);
                if (!exists) {
                    scrollTargetRef.current = post.id;
                    commitPosts(previous => [post as Post, ...previous]);
                }
                window.requestAnimationFrame(maybeAutoLoad);
            }

            setPostText('');
            clearComposerPhotos();
            setComposerStatus('Пост опубликован.', 'success');
        } catch (error) {
            setComposerStatus(describeError(error), 'error');
        } finally {
            composerBusyRef.current = false;
            setComposerBusy(false);
        }
    };

    const handlePostDeleted = (postID: string) => {
        const next = postsRef.current.filter(post => post.id !== postID);
        commitPosts(() => next);

        if (next.length === 0 && !exhaustedRef.current) {
            autoLoadPausedRef.current = false;
            setAutoLoadPaused(false);
            void loadFeedRef.current();
        }
    };

    const trimmedText = postText.trim();
    const textLength = Array.from(postText).length;
    const uploading = photos.some(photo => photo.status === 'uploading');
    const failed = photos.some(photo => photo.status === 'error');
    const ready = photos.filter(photo => photo.status === 'ready' && photo.id);
    const submitDisabled = composerBusy
        || uploading
        || failed
        || (trimmedText.length === 0 && ready.length === 0)
        || textLength > MAX_POST_LENGTH;

    const count = posts.length;
    const showEmpty = exhausted && count === 0 && !loading && !initialError;
    const showLoadMore = feedStarted && !loading && !exhausted;

    const onDragOver = (event: DragEvent<HTMLFormElement>) => {
        if (!event.dataTransfer.types.includes('Files')) {
            return;
        }
        event.preventDefault();
        setDragOver(true);
    };

    const onDragLeave = (event: DragEvent<HTMLFormElement>) => {
        const related = event.relatedTarget;
        if (!(related instanceof Node) || !event.currentTarget.contains(related)) {
            setDragOver(false);
        }
    };

    const onDrop = (event: DragEvent<HTMLFormElement>) => {
        if (!event.dataTransfer.files.length) {
            return;
        }
        event.preventDefault();
        setDragOver(false);
        addPhotos(event.dataTransfer.files);
    };

    return (
        <NowProvider>
            <PhotoLightboxProvider>
                <SiteNav />

                <header className="feed-topbar">
                    <div className="feed-topbar-inner">
                        <UserSearch />
                    </div>
                </header>

                <main className="feed-main">
                    <h1 className="visually-hidden">Лента постов</h1>

                    <section className="composer-card" aria-labelledby="composer-title">
                        {currentUser ? (
                            <Avatar
                                userID={currentUser.id}
                                label={displayName(currentUser)}
                                className="composer-avatar"
                            />
                        ) : (
                            <div id="composer-avatar" className="avatar composer-avatar" aria-hidden="true" />
                        )}

                        <form
                            id="post-form"
                            className={`composer-form${dragOver ? ' drag-over' : ''}`}
                            ref={formRef}
                            onSubmit={(event) => { void onPostSubmit(event); }}
                            onDragOver={onDragOver}
                            onDragLeave={onDragLeave}
                            onDrop={onDrop}
                        >
                            <label htmlFor="post-text" className="visually-hidden">Текст поста</label>
                            <textarea
                                id="post-text"
                                className="composer-input"
                                rows={2}
                                maxLength={MAX_POST_LENGTH}
                                placeholder="Поделитесь чем-нибудь…"
                                ref={postTextRef}
                                value={postText}
                                onChange={event => setPostText(event.target.value)}
                                onKeyDown={(event) => {
                                    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
                                        event.preventDefault();
                                        formRef.current?.requestSubmit();
                                    }
                                }}
                                onPaste={(event) => {
                                    const files = Array.from(event.clipboardData.files || []);
                                    if (files.length === 0) {
                                        return;
                                    }
                                    event.preventDefault();
                                    addPhotos(files);
                                }}
                            />

                            <div id="post-photos" className="composer-photos" hidden={photos.length === 0}>
                                {photos.map(item => (
                                    <div
                                        key={item.key}
                                        className={`composer-photo ${item.status}`}
                                        title={item.status === 'error'
                                            ? (item.error || 'Не удалось загрузить фото.')
                                            : undefined}
                                    >
                                        <img src={item.previewURL} alt="" />
                                        <button
                                            type="button"
                                            className="composer-photo-remove"
                                            aria-label="Удалить фото"
                                            onClick={() => removePhoto(item)}
                                        >
                                            ×
                                        </button>
                                        {item.status === 'uploading' && (
                                            <span className="composer-photo-status">Загрузка…</span>
                                        )}
                                        {item.status === 'error' && (
                                            <>
                                                <span className="composer-photo-status error">Ошибка</span>
                                            </>
                                        )}
                                    </div>
                                ))}
                            </div>

                            <div className="composer-footer">
                                <button
                                    type="button"
                                    id="post-photo-button"
                                    className="composer-attach"
                                    title="Прикрепить фото"
                                    aria-label="Прикрепить фото"
                                    onClick={() => photoInputRef.current?.click()}
                                >
                                    <svg viewBox="0 0 24 24" aria-hidden="true">
                                        <path d="M4 5h16v14H4z M8 15l3-3 2 2 3-4 2 3" />
                                        <circle cx="8.5" cy="9" r="1.25" />
                                    </svg>
                                </button>
                                <input
                                    type="file"
                                    id="post-photo-input"
                                    className="visually-hidden"
                                    accept="image/jpeg,image/png,image/webp"
                                    multiple
                                    ref={photoInputRef}
                                    onChange={(event) => {
                                        addPhotos(event.currentTarget.files);
                                        event.currentTarget.value = '';
                                    }}
                                />

                                <span className="composer-hint">До 10 фото · Ctrl + Enter — отправить</span>
                                <span className={`composer-counter${textLength > MAX_POST_LENGTH - 200 ? ' limit' : ''}`}>
                                    {textLength} / {MAX_POST_LENGTH}
                                </span>
                                <button
                                    type="submit"
                                    id="post-submit"
                                    className="primary-btn"
                                    disabled={submitDisabled}
                                >
                                    Опубликовать
                                </button>
                            </div>

                            <div
                                id="post-status"
                                className={`inline-status${composerStatus.kind ? ` ${composerStatus.kind}` : ''}`}
                                role="status"
                            >
                                {composerStatus.text}
                            </div>
                        </form>
                    </section>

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
                        <h2>Пока здесь пусто</h2>
                        <p>Здесь появятся ваши посты и посты людей, на которых вы подписаны.</p>
                        <Link to="/chat.html" className="secondary-btn">Вернуться в чаты</Link>
                    </section>

                    <div className="feed-more">
                        <button
                            type="button"
                            id="load-more"
                            className="secondary-btn"
                            hidden={!showLoadMore}
                            disabled={loading}
                            onClick={() => {
                                autoLoadPausedRef.current = false;
                                setAutoLoadPaused(false);
                                void loadFeedRef.current();
                            }}
                        >
                            {autoLoadPaused ? 'Повторить' : 'Показать ещё'}
                        </button>
                        <span id="feed-loading" className="feed-loading" hidden={!loading}>
                            <span className="spinner" aria-hidden="true" />
                            Загрузка…
                        </span>
                        <span
                            id="feed-end"
                            className="feed-end"
                            hidden={loading || !exhausted || count === 0}
                        >
                            Вы посмотрели все посты
                        </span>
                    </div>

                    <div id="feed-sentinel" className="feed-sentinel" aria-hidden="true" ref={sentinelRef} />
                </main>

                <Toast />
            </PhotoLightboxProvider>
        </NowProvider>
    );
}
