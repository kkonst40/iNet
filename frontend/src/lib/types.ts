export interface AuthProfile {
    id: string;
    login: string;
    nickname?: string;
    avatar_url?: string | null;
    photo_url?: string | null;
    bio?: string | null;
    birth_date?: string | null;
    created_at?: string;
    updated_at?: string;
}

export interface FeedUserProfile {
    id: string;
    login: string;
    nickname: string;
    posts_count: number;
    followers_count: number;
    following_count: number;
    is_following: boolean;
    is_me: boolean;
}

export interface FeedUserInfo {
    id: string;
    login: string;
    nickname?: string;
}

export interface PostPhoto {
    id: string;
    url: string;
    thumb_url?: string;
    width?: number;
    height?: number;
    position?: number;
}

export interface Post {
    id: string;
    author_id: string;
    author_login: string;
    author_nickname?: string;
    text: string;
    created_at: string;
    likes_count: number;
    comments_count: number;
    liked_by_me: boolean;
    photos?: PostPhoto[];
}

export interface CommentNode {
    id: string;
    post_id?: string;
    author_id: string;
    author_login: string;
    author_nickname?: string;
    parent_comment_id?: string | null;
    text: string;
    created_at: string;
    replies: CommentNode[];
}

export interface LikeResult {
    likes_count: number;
    liked_by_me: boolean;
}

export interface PostPage {
    posts?: Post[];
    next_cursor?: string | null;
}

export interface CommentPage {
    comments?: CommentNode[];
    next_cursor?: string | null;
}

export interface UsersPage {
    users?: FeedUserInfo[];
    next_cursor?: string | null;
}

export interface UploadedAsset {
    id: string;
    kind?: string;
    file_name?: string;
    width?: number;
    height?: number;
    content_type?: string;
    size?: number;
    url?: string;
    thumb_url?: string;
}

export interface ProfileDetails extends AuthProfile {
    photo_url?: string | null;
    avatar_url?: string | null;
}

export interface AvatarItem {
    user_id: string;
    avatar_url?: string | null;
}

export interface Chat {
    id: string;
    name: string;
    is_group: boolean;
    last_message_at: string;
    interlocutor_id?: string | null;
}

export interface ChatUser {
    id: string;
    chat_id?: string;
    login?: string;
    nickname?: string;
    user_name?: string;
    role: 'common' | 'admin' | 'owner' | string;
}

export interface ChatAttachment {
    id: string;
    kind?: string;
    file_name?: string;
    width?: number;
    height?: number;
    content_type?: string;
    size?: number;
    url?: string;
    thumb_url?: string;
}

export interface ReplyTarget {
    msgId: string;
    userId?: string | null;
    userName?: string;
    text: string;
    attachmentCount?: number;
}

export interface ForwardedFrom {
    userId?: string | null;
    userName?: string;
}

export interface ChatMessage {
    msgId: string;
    userId?: string | null;
    userName?: string;
    text: string;
    attachments?: ChatAttachment[];
    replyTo?: ReplyTarget | null;
    forwardedFrom?: ForwardedFrom | null;
}

export interface HistoryMessage {
    id: string;
    user_id?: string | null;
    user_name?: string;
    text: string;
    attachments?: ChatAttachment[] | null;
    reply_to?: {
        id: string;
        user_id?: string | null;
        user_name?: string;
        text: string;
        attachment_count?: number;
    } | null;
    forwarded_from?: {
        user_id?: string | null;
        user_name?: string;
    } | null;
}

export interface WsEventPayload {
    msg_id?: string;
    user_id?: string | null;
    user_name?: string;
    text?: string;
    attachments?: ChatAttachment[];
    reply_to?: {
        msg_id: string;
        user_id?: string | null;
        user_name?: string;
        text: string;
        attachment_count?: number;
    } | null;
    forwarded_from?: {
        user_id?: string | null;
        user_name?: string;
    } | null;
}

export interface WsEvent {
    type: string;
    chat_id: string;
    payload?: WsEventPayload;
}
