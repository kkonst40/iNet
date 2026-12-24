import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Avatar } from '../../components/Avatar';
import { RelativeTime } from '../../components/RelativeTime';
import {
    createComment,
    deleteComment,
    describeError,
    getComments,
} from '../../lib/api';
import {
    displayName,
    loginHandle,
    plural,
    userPageURL,
} from '../../lib/format';
import type { AuthProfile, CommentNode } from '../../lib/types';

const PAGE_SIZE = 20;
const MAX_INDENT_DEPTH = 3;
const MAX_COMMENT_LENGTH = 2000;

type StatusKind = '' | 'success' | 'error' | 'pending';
interface Status {
    text: string;
    kind: StatusKind;
}

interface CommentsSectionProps {
    postId: string;
    open: boolean;
    currentUser: AuthProfile | null;
    onCountChange: (delta: number) => void;
}

export function CommentsSection({ postId, open, currentUser, onCountChange }: CommentsSectionProps) {
    const [roots, setRoots] = useState<CommentNode[]>([]);
    const [loaded, setLoaded] = useState(false);
    const [loading, setLoading] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [loadError, setLoadError] = useState('');
    const [moreError, setMoreError] = useState('');
    const [nextCursor, setNextCursor] = useState<string | null>(null);
    const [replyTo, setReplyTo] = useState<CommentNode | null>(null);
    const [input, setInput] = useState('');
    const [status, setStatus] = useState<Status>({ text: '', kind: '' });

    const listRef = useRef<HTMLDivElement>(null);
    const formRef = useRef<HTMLFormElement>(null);
    const inputRef = useRef<HTMLTextAreaElement>(null);
    const loadingRef = useRef(false);
    const loadedRef = useRef(false);
    const submittingRef = useRef(false);
    const deletingRef = useRef(new Set<string>());
    const currentUserID = currentUser ? currentUser.id : null;

    const setStatusMessage = (text: string, kind: StatusKind = '') => {
        setStatus({ text, kind });
    };

    useLayoutEffect(() => {
        if (inputRef.current) {
            autoGrow(inputRef.current, 160);
        }
    }, [input]);

    useEffect(() => {
        if (!open) {
            setReplyTo(null);
            return;
        }
        if (!loadedRef.current && !loadingRef.current) {
            void loadFirstPage();
        }
        // The initial page load runs only when the section is opened.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open]);

    const loadFirstPage = async () => {
        if (loadingRef.current) {
            return;
        }

        loadingRef.current = true;
        setLoading(true);
        setLoadError('');
        setMoreError('');
        setStatusMessage('');

        try {
            const data = await getComments(postId, { count: PAGE_SIZE });
            setRoots(normalizeComments(data && data.comments));
            setNextCursor((data && data.next_cursor) || null);
            loadedRef.current = true;
            setLoaded(true);
            setStatusMessage('');
        } catch (error) {
            setLoadError(describeError(error));
            setRoots([]);
            setNextCursor(null);
        } finally {
            loadingRef.current = false;
            setLoading(false);
        }
    };

    const loadMore = async () => {
        if (loadingRef.current || !nextCursor) {
            return;
        }

        loadingRef.current = true;
        setLoading(true);
        setMoreError('');

        try {
            const data = await getComments(postId, {
                from: nextCursor,
                count: PAGE_SIZE,
            });

            const comments = normalizeComments(data && data.comments);
            setRoots(current => [...current, ...comments]);
            setNextCursor((data && data.next_cursor) || null);
            setStatusMessage('');
        } catch (error) {
            const message = describeError(error);
            setMoreError(message);
            setStatusMessage(message, 'error');
        } finally {
            loadingRef.current = false;
            setLoading(false);
        }
    };

    const clearReply = () => {
        setReplyTo(null);
    };

    const setReply = (comment: CommentNode) => {
        setReplyTo(comment);
        inputRef.current?.focus();
    };

    const submit = async () => {
        if (submittingRef.current) {
            return;
        }

        const text = input.trim();
        if (!text) {
            inputRef.current?.focus();
            setStatusMessage('Введите текст комментария.', 'error');
            return;
        }

        submittingRef.current = true;
        setSubmitting(true);
        setStatusMessage('Отправляем…');

        try {
            const parentID = replyTo ? replyTo.id : null;
            const commentID = await createComment(postId, text, parentID);

            const created: CommentNode = {
                id: commentID,
                post_id: postId,
                author_id: currentUserID || '',
                author_login: currentUser ? currentUser.login : '',
                author_nickname: currentUser ? displayName(currentUser) : '',
                parent_comment_id: parentID,
                text,
                created_at: new Date().toISOString(),
                replies: [],
            };

            setRoots(current => insertComment(current, created, parentID));
            setLoadError('');
            setInput('');
            setReplyTo(null);
            onCountChange(1);
            setStatusMessage('Комментарий добавлен.', 'success');

            window.requestAnimationFrame(() => {
                const node = listRef.current?.querySelector(`[data-comment-id="${commentID}"]`);
                if (node && node instanceof HTMLElement) {
                    node.scrollIntoView({ block: 'nearest' });
                }
            });
        } catch (error) {
            setStatusMessage(describeError(error), 'error');
        } finally {
            submittingRef.current = false;
            setSubmitting(false);
        }
    };

    const removeComment = async (comment: CommentNode) => {
        if (deletingRef.current.has(comment.id)) {
            return;
        }

        const count = countSubtree(comment);
        const message = count > 1
            ? `Удалить комментарий и ${count - 1} ${plural(count - 1, 'ответ', 'ответа', 'ответов')}?`
            : 'Удалить комментарий?';

        if (!window.confirm(message)) {
            return;
        }

        deletingRef.current.add(comment.id);
        setStatusMessage('Удаляем…');

        try {
            await deleteComment(comment.id);
            setRoots(current => removeFromTree(current, comment.id));

            if (replyTo && subtreeContains(comment, replyTo.id)) {
                setReplyTo(null);
            }

            onCountChange(-count);
            setStatusMessage('Комментарий удалён.', 'success');
        } catch (error) {
            setStatusMessage(describeError(error), 'error');
        } finally {
            deletingRef.current.delete(comment.id);
        }
    };

    const showLoading = (loading || (!loaded && !loadError)) && roots.length === 0;
    const showMore = Boolean(moreError) || Boolean(nextCursor);
    const moreLabel = moreError ? 'Повторить' : 'Показать ещё комментарии';

    return (
        <section className="comments-section" hidden={!open}>
            <div className="comments-list" ref={listRef}>
                {showLoading ? (
                    <div className="comments-empty">Загрузка комментариев…</div>
                ) : loadError ? (
                    <div className="comments-empty">
                        {loadError}{' '}
                        <button
                            type="button"
                            className="link-btn"
                            onClick={() => { void loadFirstPage(); }}
                        >
                            Повторить
                        </button>
                    </div>
                ) : roots.length === 0 ? (
                    <div className="comments-empty">Комментариев пока нет. Будьте первым.</div>
                ) : (
                    roots.map(comment => (
                        <CommentItem
                            key={comment.id}
                            comment={comment}
                            depth={0}
                            currentUserID={currentUserID}
                            onReply={setReply}
                            onDelete={(item) => { void removeComment(item); }}
                        />
                    ))
                )}
            </div>

            <button
                type="button"
                className="link-btn comments-more"
                hidden={loading || !showMore}
                onClick={() => { void loadMore(); }}
            >
                {moreLabel}
            </button>

            <form
                className="comment-form"
                ref={formRef}
                onSubmit={(event) => {
                    event.preventDefault();
                    void submit();
                }}
            >
                <div className="reply-banner" hidden={!replyTo}>
                    <span className="reply-banner-text">
                        {replyTo ? `Ответ на ${displayName(replyTo)}` : ''}
                    </span>
                    <button
                        type="button"
                        className="reply-cancel"
                        aria-label="Отменить ответ"
                        onClick={clearReply}
                    >
                        ×
                    </button>
                </div>

                <div className="comment-form-row">
                    <div className="comment-form-avatar-slot">
                        <Avatar
                            userID={currentUserID}
                            label={displayName(currentUser)}
                            className="comment-form-avatar"
                        />
                    </div>
                    <textarea
                        className="comment-input"
                        rows={1}
                        maxLength={MAX_COMMENT_LENGTH}
                        aria-label="Комментарий"
                        placeholder="Написать комментарий…"
                        required
                        ref={inputRef}
                        value={input}
                        onChange={event => setInput(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
                                event.preventDefault();
                                formRef.current?.requestSubmit();
                            }
                        }}
                    />
                    <button type="submit" className="primary-btn comment-submit" disabled={submitting}>
                        Отправить
                    </button>
                </div>

                <div
                    className={`inline-status comment-status${status.kind ? ` ${status.kind}` : ''}`}
                    role="status"
                >
                    {status.text}
                </div>
            </form>
        </section>
    );
}

interface CommentItemProps {
    comment: CommentNode;
    depth: number;
    currentUserID: string | null;
    onReply: (comment: CommentNode) => void;
    onDelete: (comment: CommentNode) => void;
}

function CommentItem({ comment, depth, currentUserID, onReply, onDelete }: CommentItemProps) {
    const authorURL = userPageURL(comment.author_id);
    const authorName = displayName(comment);
    const canDelete = Boolean(currentUserID) && comment.author_id === currentUserID;

    return (
        <div className="comment" data-comment-id={comment.id}>
            <Link
                to={authorURL}
                className="comment-avatar-link"
                aria-label={`Посты пользователя ${authorName}`}
            >
                <Avatar
                    userID={comment.author_id}
                    label={authorName}
                    className="comment-avatar"
                />
            </Link>

            <div className="comment-body">
                <div className="comment-head">
                    <Link className="comment-author" to={authorURL}>
                        {authorName}
                    </Link>
                    <Link className="comment-login" to={authorURL}>
                        {loginHandle(comment.author_login)}
                    </Link>
                    <RelativeTime className="comment-time" isoTime={comment.created_at} />
                </div>

                <p className="comment-text">{comment.text}</p>

                <div className="comment-actions">
                    <button
                        type="button"
                        className="link-btn comment-reply"
                        onClick={() => onReply(comment)}
                    >
                        Ответить
                    </button>
                    <button
                        type="button"
                        className="link-btn comment-delete"
                        hidden={!canDelete}
                        onClick={() => onDelete(comment)}
                    >
                        Удалить
                    </button>
                </div>

                <div className={`comment-replies${depth >= MAX_INDENT_DEPTH ? ' comment-replies-flat' : ''}`}>
                    {comment.replies.map(reply => (
                        <CommentItem
                            key={reply.id}
                            comment={reply}
                            depth={depth + 1}
                            currentUserID={currentUserID}
                            onReply={onReply}
                            onDelete={onDelete}
                        />
                    ))}
                </div>
            </div>
        </div>
    );
}

function normalizeComments(comments: CommentNode[] | undefined): CommentNode[] {
    if (!Array.isArray(comments)) {
        return [];
    }
    return comments.map(normalizeComment);
}

function normalizeComment(comment: CommentNode): CommentNode {
    return {
        ...comment,
        replies: normalizeComments(comment && comment.replies),
    };
}

function insertComment(
    roots: CommentNode[],
    created: CommentNode,
    parentID: string | null,
): CommentNode[] {
    if (!parentID) {
        return [created, ...roots];
    }

    const result = addReply(roots, parentID, created);
    return result.found ? result.roots : [created, ...roots];
}

function addReply(
    roots: CommentNode[],
    parentID: string,
    created: CommentNode,
): { roots: CommentNode[]; found: boolean } {
    let found = false;
    const next = roots.map(comment => {
        if (found) {
            return comment;
        }
        if (comment.id === parentID) {
            found = true;
            return { ...comment, replies: [...comment.replies, created] };
        }
        const nested = addReply(comment.replies, parentID, created);
        if (nested.found) {
            found = true;
            return { ...comment, replies: nested.roots };
        }
        return comment;
    });
    return { roots: found ? next : roots, found };
}

function removeFromTree(roots: CommentNode[], commentID: string): CommentNode[] {
    let changed = false;
    const next: CommentNode[] = [];

    for (const comment of roots) {
        if (comment.id === commentID) {
            changed = true;
            continue;
        }
        const replies = removeFromTree(comment.replies, commentID);
        if (replies !== comment.replies) {
            changed = true;
            next.push({ ...comment, replies });
        } else {
            next.push(comment);
        }
    }

    return changed ? next : roots;
}

function subtreeContains(comment: CommentNode, commentID: string): boolean {
    if (comment.id === commentID) {
        return true;
    }
    return comment.replies.some(reply => subtreeContains(reply, commentID));
}

function countSubtree(comment: CommentNode): number {
    return 1 + comment.replies.reduce((sum, reply) => sum + countSubtree(reply), 0);
}

function autoGrow(element: HTMLTextAreaElement, maxHeight: number): void {
    element.style.height = 'auto';
    element.style.height = `${Math.min(element.scrollHeight, maxHeight)}px`;
}
