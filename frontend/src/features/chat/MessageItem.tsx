import { Avatar } from '../../components/Avatar';
import { authorColor } from '../../lib/format';
import type { ChatAttachment, ChatMessage } from '../../lib/types';
import { MessageAttachments } from './MessageAttachments';
import type { MediaBlobCache } from './media';

interface MessageItemProps {
    message: ChatMessage;
    currentUserID: string | null;
    selected: boolean;
    selectionMode: boolean;
    highlighted: boolean;
    mediaCache: MediaBlobCache;
    onFocusMessage: (messageID: string) => void;
    onOpenLightbox: (images: ChatAttachment[], index: number) => void;
    showAttachmentStatus: (text: string, kind?: 'error') => void;
}

export function MessageItem({
    message,
    currentUserID,
    selected,
    selectionMode,
    highlighted,
    mediaCache,
    onFocusMessage,
    onOpenLightbox,
    showAttachmentStatus,
}: MessageItemProps) {
    const isOwn = Boolean(
        currentUserID
        && message.userId != null
        && String(message.userId) === String(currentUserID),
    );

    const authorName = message.userName || (message.userId == null ? '' : String(message.userId));
    const attachmentCount = Array.isArray(message.attachments) ? message.attachments.length : 0;

    const classes = `message${isOwn ? ' own' : ''}${selected ? ' selected' : ''}${highlighted ? ' highlight' : ''}`;

    let replyAuthor = '';
    let forwardedAuthor = '';
    if (message.replyTo) {
        const reply = message.replyTo;
        replyAuthor = currentUserID && reply.userId
            && String(reply.userId) === String(currentUserID)
            ? 'Я'
            : (reply.userName || (reply.userId == null ? '' : String(reply.userId)));
    }
    if (message.forwardedFrom) {
        const forwarded = message.forwardedFrom;
        const isCurrent = currentUserID && forwarded.userId
            && String(forwarded.userId) === String(currentUserID);
        forwardedAuthor = isCurrent
            ? 'вас'
            : (forwarded.userName || (forwarded.userId == null ? '' : String(forwarded.userId)));
    }

    return (
        <div
            id={`msg-${message.msgId}`}
            className={classes}
            data-message-id={String(message.msgId)}
            data-user-id={message.userId == null ? '' : String(message.userId)}
            data-user-name={message.userName || ''}
            data-forwarded={message.forwardedFrom ? '1' : '0'}
            data-attachment-count={String(attachmentCount)}
        >
            <span className="select-mark" aria-hidden="true">✓</span>

            <Avatar
                userID={message.userId}
                label={message.userName}
                className="sender-avatar"
                variant="chat"
            />

            <div className="message-body">
                <div
                    className="message-author"
                    style={{ color: authorColor(String(message.userId || authorName)) }}
                >
                    {authorName}
                </div>

                {message.replyTo && (
                    <div
                        className="reply-quote"
                        title="Перейти к сообщению"
                        onClick={() => {
                            if (!selectionMode && message.replyTo) {
                                onFocusMessage(message.replyTo.msgId);
                            }
                        }}
                    >
                        <div className="reply-quote-author">{replyAuthor}:</div>
                        <div className="reply-quote-text">{message.replyTo.text || 'Вложение'}</div>
                    </div>
                )}

                {message.forwardedFrom && (
                    <div className="forwarded-label">Переслано от {forwardedAuthor}</div>
                )}

                <span className="text-content">{message.text}</span>

                <MessageAttachments
                    attachments={message.attachments}
                    mediaCache={mediaCache}
                    selectionMode={selectionMode}
                    onOpenLightbox={onOpenLightbox}
                    showAttachmentStatus={showAttachmentStatus}
                />
            </div>
        </div>
    );
}
