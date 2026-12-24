import { apiFetch } from './auth';
import { ApiError, readErrorMessage } from './errors';
import type {
    AvatarItem,
    CommentPage,
    FeedUserProfile,
    LikeResult,
    Post,
    PostPage,
    ProfileDetails,
    UploadedAsset,
    UsersPage,
} from './types';

export { ApiError, describeError } from './errors';

interface RequestOptions {
    method?: string;
    body?: unknown;
    rawResponse?: boolean;
}

async function request<T = unknown>(
    url: string,
    { method = 'GET', body, rawResponse = false }: RequestOptions = {},
): Promise<T> {
    const options: RequestInit = { method };
    if (body !== undefined) {
        options.headers = { 'Content-Type': 'application/json' };
        options.body = JSON.stringify(body);
    }

    const response = await apiFetch(url, options);

    if (!response.ok) {
        throw new ApiError(await readErrorMessage(response), response.status);
    }

    if (rawResponse) {
        return response as unknown as T;
    }

    if (response.status === 204) {
        return null as T;
    }

    try {
        return await response.json() as T;
    } catch {
        return null as T;
    }
}

function feedRequest<T = unknown>(path: string, options?: RequestOptions): Promise<T> {
    return request<T>(`/api/feed${path}`, options);
}

function profileRequest<T = unknown>(path: string, options?: RequestOptions): Promise<T> {
    return request<T>(`/api/profile${path}`, options);
}

function pageQuery({ from, count }: { from?: string | null; count?: number }): string {
    const params = new URLSearchParams();
    if (from) {
        params.set('from', from);
    }
    if (count) {
        params.set('count', String(count));
    }

    const query = params.toString();
    return query ? `?${query}` : '';
}

export function getFeed(options: { from?: string | null; count?: number } = {}): Promise<PostPage> {
    return feedRequest(`/feed${pageQuery(options)}`);
}

export function getPost(postID: string): Promise<Post> {
    return feedRequest(`/posts/${encodeURIComponent(postID)}`);
}

export function getFeedUserProfile(userID: string): Promise<FeedUserProfile> {
    return feedRequest(`/users/${encodeURIComponent(userID)}`);
}

export function getUserProfileByLogin(login: string): Promise<FeedUserProfile> {
    return feedRequest(`/users/by-login?login=${encodeURIComponent(login)}`);
}

export function getUserPosts(
    userID: string,
    options: { from?: string | null; count?: number } = {},
): Promise<PostPage> {
    return feedRequest(`/users/${encodeURIComponent(userID)}/posts${pageQuery(options)}`);
}

export function getFollowers(
    userID: string,
    options: { from?: string | null; count?: number } = {},
): Promise<UsersPage> {
    return feedRequest(`/users/${encodeURIComponent(userID)}/followers${pageQuery(options)}`);
}

export function getFollowing(
    userID: string,
    options: { from?: string | null; count?: number } = {},
): Promise<UsersPage> {
    return feedRequest(`/users/${encodeURIComponent(userID)}/following${pageQuery(options)}`);
}

export function followUser(userID: string): Promise<unknown> {
    return feedRequest(`/users/${encodeURIComponent(userID)}/subscription`, {
        method: 'PUT',
    });
}

export function unfollowUser(userID: string): Promise<unknown> {
    return feedRequest(`/users/${encodeURIComponent(userID)}/subscription`, {
        method: 'DELETE',
    });
}

export async function createPost(text: string, photoIDs: string[] = []): Promise<string> {
    const response = await feedRequest<Response>('/posts', {
        method: 'POST',
        body: { text, photo_ids: photoIDs },
        rawResponse: true,
    });

    return locationID(response, '/posts/');
}

export async function uploadPostPhoto(file: File): Promise<UploadedAsset> {
    const formData = new FormData();
    formData.append('photo', file);

    const response = await apiFetch('/api/media/uploads?purpose=post', {
        method: 'POST',
        body: formData,
    });

    if (!response.ok) {
        throw new ApiError(await readErrorMessage(response), response.status);
    }

    return await response.json() as UploadedAsset;
}

export async function deletePostPhoto(mediaID: string): Promise<void> {
    const response = await apiFetch(
        `/api/media/uploads/${encodeURIComponent(mediaID)}`,
        { method: 'DELETE' },
    );

    if (response.ok || response.status === 404) {
        return;
    }

    throw new ApiError(await readErrorMessage(response), response.status);
}

export function deletePost(postID: string): Promise<unknown> {
    return feedRequest(`/posts/${encodeURIComponent(postID)}`, { method: 'DELETE' });
}

export function setPostLike(postID: string, liked: boolean): Promise<LikeResult | null> {
    return feedRequest(`/posts/${encodeURIComponent(postID)}/likes`, {
        method: liked ? 'POST' : 'DELETE',
    });
}

export function getComments(
    postID: string,
    options: { from?: string | null; count?: number } = {},
): Promise<CommentPage> {
    return feedRequest(
        `/posts/${encodeURIComponent(postID)}/comments${pageQuery(options)}`,
    );
}

export async function createComment(
    postID: string,
    text: string,
    parentCommentID: string | null = null,
): Promise<string> {
    const body: { text: string; parent_comment_id?: string } = { text };
    if (parentCommentID) {
        body.parent_comment_id = parentCommentID;
    }

    const response = await feedRequest<Response>(
        `/posts/${encodeURIComponent(postID)}/comments`,
        {
            method: 'POST',
            body,
            rawResponse: true,
        },
    );

    return locationID(response, '/comments/');
}

export function deleteComment(commentID: string): Promise<unknown> {
    return feedRequest(`/comments/${encodeURIComponent(commentID)}`, { method: 'DELETE' });
}

export function getMyProfile(): Promise<ProfileDetails> {
    return profileRequest('/me');
}

export function getUserProfileDetails(userID: string): Promise<ProfileDetails> {
    return profileRequest(`/profiles/${encodeURIComponent(userID)}`);
}

export function getAvatars(userIDs: string[]): Promise<{ avatars?: AvatarItem[] }> {
    const ids = userIDs.map(encodeURIComponent).join(',');
    return profileRequest(`/avatars?ids=${ids}`);
}

function locationID(response: Response, prefix: string): string {
    const location = response.headers.get('Location') || '';
    const parts = location.split('/').filter(Boolean);
    const id = parts.length > 0 ? parts[parts.length - 1] : '';

    if (!id || !location.includes(prefix)) {
        throw new ApiError('Сервер не вернул идентификатор созданного объекта.', 500);
    }

    return id;
}
