import {
    describeError,
    followUser,
    getMyProfile,
    getUserPosts,
    getUserProfile,
    getUserProfileByLogin,
    getUserProfileDetails,
    unfollowUser
} from '../feed/api.js';
import { createAvatar, primeAvatar } from '../feed/avatars.js';
import {
    displayName,
    formatCount,
    loginHandle,
    plural
} from '../feed/format.js';
import { createPostCard, openPhotoPreview, refreshRelativeTimes } from '../feed/posts.js';
import { setStatus, showToast } from '../feed/ui.js';

const PAGE_SIZE = 10;

const elements = {
    profileStatus: document.getElementById('profile-status'),
    userProfile: document.getElementById('user-profile'),
    userAvatarSlot: document.getElementById('user-avatar-slot'),
    userName: document.getElementById('user-name'),
    userLogin: document.getElementById('user-login'),
    postsCount: document.getElementById('user-posts-count'),
    postsLabel: document.getElementById('user-posts-label'),
    followersCount: document.getElementById('user-followers-count'),
    followersLabel: document.getElementById('user-followers-label'),
    followersLink: document.getElementById('user-followers-link'),
    followingCount: document.getElementById('user-following-count'),
    followingLabel: document.getElementById('user-following-label'),
    followingLink: document.getElementById('user-following-link'),
    followButton: document.getElementById('follow-btn'),
    selfBadge: document.getElementById('user-self-badge'),
    editProfileLink: document.getElementById('edit-profile-link'),
    userNote: document.getElementById('user-note'),
    postsHeader: document.getElementById('user-posts-header'),
    postsTotal: document.getElementById('user-posts-total'),
    feedList: document.getElementById('feed-list'),
    feedStatus: document.getElementById('feed-status'),
    feedEmpty: document.getElementById('feed-empty'),
    emptyTitle: document.getElementById('feed-empty-title'),
    emptyText: document.getElementById('feed-empty-text'),
    emptyAction: document.getElementById('feed-empty-action'),
    feedLoading: document.getElementById('feed-loading'),
    feedEnd: document.getElementById('feed-end'),
    loadMore: document.getElementById('load-more'),
    sentinel: document.getElementById('feed-sentinel')
};

const state = {
    currentUser: null,
    profile: null,
    nextCursor: null,
    loading: false,
    exhausted: false,
    autoLoadPaused: false,
    initialError: '',
    count: 0,
    followBusy: false,
    photoURL: ''
};

init().catch(error => {
    console.error('user page init failed', error);
    showProfileError(describeError(error), () => window.location.reload());
});

async function init() {
    bindEvents();
    setupInfiniteScroll();

    await loadCurrentUser();

    const target = readTarget();
    if (!target) {
        showProfileError(
            'Пользователь не указан. Откройте страницу из ленты или профиля.',
            null
        );
        return;
    }

    await loadProfile(target);
}

function bindEvents() {
    elements.followButton.addEventListener('click', onFollowToggle);
    elements.loadMore.addEventListener('click', () => {
        state.autoLoadPaused = false;
        loadPosts();
    });

    window.setInterval(() => refreshRelativeTimes(), 60_000);
    document.addEventListener('visibilitychange', () => {
        if (!document.hidden) {
            refreshRelativeTimes();
        }
    });
}

function setupInfiniteScroll() {
    if (!('IntersectionObserver' in window)) {
        return;
    }

    const observer = new IntersectionObserver(entries => {
        if (entries.some(entry => entry.isIntersecting)) {
            maybeAutoLoad();
        }
    }, { rootMargin: '600px 0px' });

    observer.observe(elements.sentinel);
}

function readTarget() {
    const params = new URLSearchParams(window.location.search);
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

async function loadCurrentUser() {
    try {
        state.currentUser = await getMyProfile();
    } catch (error) {
        console.warn('load current profile failed', error);
        const userID = window.auth.getUserID();
        if (userID) {
            state.currentUser = {
                id: userID,
                login: window.auth.getUserName() || '',
                nickname: ''
            };
        }
    }

    if (!state.currentUser) {
        return;
    }

    primeAvatar(state.currentUser.id, state.currentUser.avatar_url);
}

async function loadProfile(target) {
    showProfileLoading();

    try {
        const profile = target.id
            ? await getUserProfile(target.id)
            : await getUserProfileByLogin(target.login);

        if (!profile || !profile.id) {
            throw new Error('Пользователь не найден.');
        }

        state.profile = profile;
        state.photoURL = await loadProfilePhoto(profile.id);

        if (!target.id) {
            const url = new URL(window.location.href);
            url.searchParams.delete('login');
            url.searchParams.set('id', profile.id);
            window.history.replaceState({}, '', url);
        }

        renderProfile();
        hideProfileStatus();
        await loadPosts({ reset: true });
    } catch (error) {
        showProfileError(describeError(error), () => window.location.reload());
    }
}

async function loadProfilePhoto(userID) {
    try {
        const details = await getUserProfileDetails(userID);
        return details && typeof details.photo_url === 'string'
            ? details.photo_url
            : '';
    } catch (error) {
        console.warn('load profile photo failed', error);
        return '';
    }
}

function renderProfile() {
    const profile = state.profile;
    const name = displayName(profile);

    elements.userProfile.hidden = false;
    elements.postsHeader.hidden = false;
    elements.userName.textContent = name;
    elements.userLogin.textContent = loginHandle(profile.login);
    document.title = `${name} — iNet`;

    const connectionsQuery = `?id=${encodeURIComponent(profile.id)}`;
    elements.followersLink.href = `/followers.html${connectionsQuery}`;
    elements.followingLink.href = `/following.html${connectionsQuery}`;

    if (state.currentUser) {
        primeAvatar(state.currentUser.id, state.currentUser.avatar_url);
    }

    const avatar = createAvatar(profile.id, name, 'user-profile-avatar');

    if (state.photoURL) {
        const avatarButton = document.createElement('button');
        avatarButton.type = 'button';
        avatarButton.className = 'user-avatar-button';
        avatarButton.setAttribute('aria-label', `Открыть фото пользователя ${name}`);
        avatarButton.appendChild(avatar);
        avatarButton.addEventListener('click', () => {
            openPhotoPreview(state.photoURL, name);
        });

        elements.userAvatarSlot.replaceWith(avatarButton);
        elements.userAvatarSlot = avatarButton;
    } else {
        elements.userAvatarSlot.replaceWith(avatar);
        elements.userAvatarSlot = avatar;
    }

    if (profile.is_me) {
        elements.followButton.hidden = true;
        elements.selfBadge.hidden = false;
        elements.editProfileLink.hidden = false;
        elements.userNote.hidden = false;
        elements.userNote.textContent =
            'Это ваша публичная страница. Новые посты публикуются в ленте.';
        elements.emptyTitle.textContent = 'У вас пока нет постов';
        elements.emptyText.textContent = 'Опубликуйте первый пост в ленте.';
        elements.emptyAction.hidden = false;
    } else {
        elements.followButton.hidden = false;
        elements.selfBadge.hidden = true;
        elements.editProfileLink.hidden = true;
        elements.userNote.hidden = true;
        elements.emptyTitle.textContent = 'Постов пока нет';
        elements.emptyText.textContent = 'У этого пользователя пока нет постов.';
        elements.emptyAction.hidden = true;
    }

    renderStats();
    renderFollowButton();
}

function renderStats() {
    const profile = state.profile;
    const posts = Number(profile.posts_count) || 0;
    const followers = Number(profile.followers_count) || 0;
    const following = Number(profile.following_count) || 0;

    elements.postsCount.textContent = formatCount(posts);
    elements.postsLabel.textContent = plural(posts, 'пост', 'поста', 'постов');

    elements.followersCount.textContent = formatCount(followers);
    elements.followersLabel.textContent = plural(
        followers, 'подписчик', 'подписчика', 'подписчиков'
    );

    elements.followingCount.textContent = formatCount(following);
    elements.followingLabel.textContent = plural(
        following, 'подписка', 'подписки', 'подписок'
    );

    elements.postsTotal.textContent = `${formatCount(posts)} ${plural(
        posts, 'пост', 'поста', 'постов'
    )}`;
}

function renderFollowButton() {
    const profile = state.profile;
    if (!profile || profile.is_me) {
        return;
    }

    const following = Boolean(profile.is_following);
    elements.followButton.textContent = following ? 'Отписаться' : 'Подписаться';
    elements.followButton.classList.toggle('primary-btn', !following);
    elements.followButton.classList.toggle('secondary-btn', following);
    elements.followButton.setAttribute('aria-pressed', String(following));
    elements.followButton.disabled = state.followBusy;
}

async function onFollowToggle() {
    const profile = state.profile;
    if (!profile || profile.is_me || state.followBusy) {
        return;
    }

    const wasFollowing = Boolean(profile.is_following);
    const previousFollowers = Number(profile.followers_count) || 0;

    state.followBusy = true;
    profile.is_following = !wasFollowing;
    profile.followers_count = Math.max(
        0,
        previousFollowers + (wasFollowing ? -1 : 1)
    );

    renderFollowButton();
    renderStats();

    try {
        if (wasFollowing) {
            await unfollowUser(profile.id);
            showToast('Вы отписались.');
        } else {
            await followUser(profile.id);
            showToast('Вы подписались.');
        }
    } catch (error) {
        profile.is_following = wasFollowing;
        profile.followers_count = previousFollowers;
        showToast(describeError(error), 'error');
    } finally {
        state.followBusy = false;
        renderFollowButton();
        renderStats();
    }
}

async function loadPosts({ reset = false } = {}) {
    if (state.loading || !state.profile) {
        return;
    }
    if (!reset && (state.exhausted || state.autoLoadPaused)) {
        return;
    }

    state.loading = true;

    if (reset) {
        state.nextCursor = null;
        state.exhausted = false;
        state.autoLoadPaused = false;
        state.initialError = '';
        state.count = 0;
        elements.feedList.replaceChildren();
        hideFeedStatus();
    }

    updatePostsChrome();

    try {
        const data = await getUserPosts(state.profile.id, {
            from: reset ? null : state.nextCursor,
            count: PAGE_SIZE
        });
        const posts = data && Array.isArray(data.posts) ? data.posts : [];

        posts.forEach(post => renderPost(post));

        state.nextCursor = (data && data.next_cursor) || null;
        state.exhausted = !state.nextCursor;
        state.initialError = '';
        hideFeedStatus();
    } catch (error) {
        const message = describeError(error);

        if (reset) {
            state.initialError = message;
            showFeedStatus(message, {
                error: true,
                retry: () => loadPosts({ reset: true })
            });
        } else {
            state.autoLoadPaused = true;
            showFeedStatus(message, {
                error: true,
                retry: () => {
                    state.autoLoadPaused = false;
                    loadPosts();
                }
            });
        }

        showToast(message, 'error');
    } finally {
        state.loading = false;
        updatePostsChrome();
        window.requestAnimationFrame(maybeAutoLoad);
    }
}

function maybeAutoLoad() {
    if (state.loading || state.exhausted || state.autoLoadPaused) {
        return;
    }

    const rect = elements.sentinel.getBoundingClientRect();
    if (rect.top <= window.innerHeight + 600) {
        loadPosts();
    }
}

function renderPost(post, { prepend = false } = {}) {
    if (elements.feedList.querySelector(`[data-post-id="${post.id}"]`)) {
        return null;
    }

    const card = createPostCard(post, {
        currentUser: state.currentUser,
        onDeleted: handlePostDeleted
    });

    if (prepend) {
        elements.feedList.prepend(card);
    } else {
        elements.feedList.appendChild(card);
    }

    state.count++;
    updatePostsChrome();
    return card;
}

function handlePostDeleted() {
    state.count = Math.max(0, state.count - 1);
    state.profile.posts_count = Math.max(
        0,
        (Number(state.profile.posts_count) || 0) - 1
    );
    renderStats();
    updatePostsChrome();

    if (state.count === 0 && !state.exhausted) {
        state.autoLoadPaused = false;
        loadPosts();
    }
}

function updatePostsChrome() {
    const showEmpty = Boolean(state.profile)
        && state.exhausted
        && state.count === 0
        && !state.loading
        && !state.initialError;

    elements.feedEmpty.hidden = !showEmpty;
    elements.feedLoading.hidden = !state.loading;

    elements.feedEnd.hidden = state.loading
        || !state.exhausted
        || state.count === 0;

    const showMore = !state.loading && !state.exhausted;
    elements.loadMore.hidden = !showMore;
    elements.loadMore.disabled = state.loading;
    elements.loadMore.textContent = state.autoLoadPaused ? 'Повторить' : 'Показать ещё';
}

function showProfileLoading() {
    elements.profileStatus.hidden = false;
    elements.profileStatus.className = 'feed-status';
    elements.profileStatus.replaceChildren(document.createTextNode('Загрузка профиля…'));
}

function showProfileError(message, retry) {
    elements.profileStatus.hidden = false;
    elements.profileStatus.className = 'feed-status error';
    elements.profileStatus.replaceChildren(document.createTextNode(message));

    if (retry) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'secondary-btn';
        button.textContent = 'Повторить';
        button.addEventListener('click', retry);
        elements.profileStatus.appendChild(button);
    }

    elements.userProfile.hidden = true;
    elements.postsHeader.hidden = true;
}

function hideProfileStatus() {
    elements.profileStatus.hidden = true;
    elements.profileStatus.className = 'feed-status';
    elements.profileStatus.replaceChildren();
}

function showFeedStatus(message, { error = false, retry = null } = {}) {
    elements.feedStatus.hidden = false;
    elements.feedStatus.className = `feed-status${error ? ' error' : ''}`;
    elements.feedStatus.replaceChildren(document.createTextNode(message));

    if (retry) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'secondary-btn';
        button.textContent = 'Повторить';
        button.addEventListener('click', () => {
            hideFeedStatus();
            retry();
        });
        elements.feedStatus.appendChild(button);
    }
}

function hideFeedStatus() {
    elements.feedStatus.hidden = true;
    elements.feedStatus.className = 'feed-status';
    elements.feedStatus.replaceChildren();
}


