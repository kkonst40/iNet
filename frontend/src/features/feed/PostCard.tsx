import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Avatar } from '../../components/Avatar';
import { usePhotoLightbox } from '../../components/PhotoLightbox';
import { RelativeTime } from '../../components/RelativeTime';
import {
    deletePost,
    describeError,
    setPostLike,
} from '../../lib/api';
import {
    displayName,
    formatCount,
    loginHandle,
    userPageURL,
} from '../../lib/format';
import { showToast } from '../../lib/toast';
import type { AuthProfile, Post, PostPhoto } from '../../lib/types';
import { CommentsSection } from './CommentsSection';

interface PostCardProps {
    post: Post;
    currentUser: AuthProfile | null;
    onDeleted: (postId: string) => void;
}

export function PostCard({ post, currentUser, onDeleted }: PostCardProps) {
    const { openPhotoLightbox } = usePhotoLightbox();
    const [liked, setLiked] = useState(Boolean(post.liked_by_me));
    const [likesCount, setLikesCount] = useState(Number(post.likes_count) || 0);
    const [commentsCount, setCommentsCount] = useState(Number(post.comments_count) || 0);
    const [commentsOpen, setCommentsOpen] = useState(false);
    const [likeBusy, setLikeBusy] = useState(false);
    const [removing, setRemoving] = useState(false);
    const deleteTimerRef = useRef<number | null>(null);

    useEffect(() => () => {
        if (deleteTimerRef.current) {
            window.clearTimeout(deleteTimerRef.current);
        }
    }, []);

    const authorName = displayName(post);
    const authorURL = userPageURL(post.author_id);
    const canDelete = Boolean(currentUser && post.author_id === currentUser.id);

    const toggleLike = async () => {
        if (likeBusy) {
            return;
        }

        const previousLiked = liked;
        const previousCount = likesCount;
        const nextLiked = !previousLiked;

        setLikeBusy(true);
        setLiked(nextLiked);
        setLikesCount(Math.max(0, previousCount + (nextLiked ? 1 : -1)));

        try {
            const result = await setPostLike(post.id, nextLiked);
            if (result) {
                setLikesCount(Number(result.likes_count) || 0);
                setLiked(Boolean(result.liked_by_me));
            }
        } catch (error) {
            setLiked(previousLiked);
            setLikesCount(previousCount);
            showToast(describeError(error), 'error');
        } finally {
            setLikeBusy(false);
        }
    };

    const removePost = async () => {
        if (!window.confirm('Удалить пост? Это действие нельзя отменить.')) {
            return;
        }

        setRemoving(true);

        try {
            await deletePost(post.id);
            deleteTimerRef.current = window.setTimeout(() => {
                deleteTimerRef.current = null;
                onDeleted(post.id);
            }, 160);
            showToast('Пост удалён.');
        } catch (error) {
            setRemoving(false);
            showToast(describeError(error), 'error');
        }
    };

    return (
        <article className={`post-card${removing ? ' removing' : ''}`} data-post-id={post.id}>
            <header className="post-header">
                <Link
                    to={authorURL}
                    className="post-avatar-link"
                    aria-label={`Посты пользователя ${authorName}`}
                >
                    <Avatar
                        userID={post.author_id}
                        label={authorName}
                        className="post-avatar"
                    />
                </Link>

                <div className="post-author">
                    <div className="post-author-line">
                        <Link className="post-author-name" to={authorURL}>{authorName}</Link>
                        <Link className="post-author-login" to={authorURL}>
                            {loginHandle(post.author_login)}
                        </Link>
                    </div>
                    <RelativeTime className="post-time" isoTime={post.created_at} />
                </div>

                {canDelete && (
                    <button
                        type="button"
                        className="icon-btn post-delete"
                        title="Удалить пост"
                        aria-label="Удалить пост"
                        disabled={removing}
                        onClick={() => { void removePost(); }}
                    >
                        <svg viewBox="0 0 24 24" aria-hidden="true">
                            <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6" />
                        </svg>
                    </button>
                )}
            </header>

            <p className="post-text">{post.text}</p>

            <PostPhotos
                post={post}
                author={authorName}
                onOpen={(photos, index) => openPhotoLightbox(photos, index, authorName)}
            />

            <footer className="post-actions">
                <button
                    type="button"
                    className={`post-action like-action${liked ? ' liked' : ''}`}
                    aria-label={liked ? 'Убрать отметку «Нравится»' : 'Нравится'}
                    aria-pressed={liked}
                    disabled={likeBusy}
                    onClick={() => { void toggleLike(); }}
                >
                    <svg className="icon heart-icon" viewBox="0 0 24 24" aria-hidden="true">
                        <path d="M21 8.25c0-2.485-2.099-4.5-4.688-4.5-1.935 0-3.597 1.126-4.312 2.733-.715-1.607-2.377-2.733-4.313-2.733C5.1 3.75 3 5.765 3 8.25c0 7.22 9 12 9 12s9-4.78 9-12z" />
                    </svg>
                    <span className="like-count">{formatCount(likesCount)}</span>
                </button>

                <button
                    type="button"
                    className={`post-action comments-action${commentsOpen ? ' expanded' : ''}`}
                    aria-label="Комментарии"
                    aria-expanded={commentsOpen}
                    onClick={() => setCommentsOpen(value => !value)}
                >
                    <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
                        <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
                    </svg>
                    <span className="comments-count">{formatCount(commentsCount)}</span>
                </button>
            </footer>

            <CommentsSection
                postId={post.id}
                open={commentsOpen}
                currentUser={currentUser}
                onCountChange={delta => {
                    setCommentsCount(current => Math.max(0, current + delta));
                }}
            />
        </article>
    );
}

function PostPhotos({
    post,
    author,
    onOpen,
}: {
    post: Post;
    author: string;
    onOpen: (photos: PostPhoto[], index: number) => void;
}) {
    const photos = (Array.isArray(post.photos) ? post.photos : [])
        .filter(photo => photo && (photo.thumb_url || photo.url));

    if (photos.length === 0) {
        return <div className="post-photos" hidden />;
    }

    const visible = photos.length > 4 ? photos.slice(0, 4) : photos;
    const sizes = photos.length === 1
        ? '(max-width: 640px) 100vw, 600px'
        : '(max-width: 640px) 50vw, 300px';

    return (
        <div className={`post-photos photos-${Math.min(photos.length, 4)}`}>
            {visible.map((photo, index) => (
                <button
                    key={`${photo.id}-${index}`}
                    type="button"
                    className="post-photo"
                    aria-label={`Открыть фото ${index + 1} из ${photos.length}`}
                    style={photos.length === 1 && photo.width && photo.height
                        ? { aspectRatio: `${photo.width} / ${photo.height}` }
                        : undefined}
                    onClick={() => onOpen(photos, index)}
                >
                    <img
                        src={photo.thumb_url || photo.url}
                        alt={photos.length === 1 ? `Фото ${author}` : `Фото ${author}, ${index + 1}`}
                        loading="lazy"
                        decoding="async"
                        {...(photo.thumb_url && photo.url
                            ? { srcSet: `${photo.thumb_url} 640w, ${photo.url} 2048w`, sizes }
                            : {})}
                        width={photo.width || undefined}
                        height={photo.height || undefined}
                    />
                    {index === 3 && photos.length > 4 && (
                        <span className="post-photo-more">+{photos.length - 4}</span>
                    )}
                </button>
            ))}
        </div>
    );
}
