import {
    describeError,
    getFollowers,
    getFollowing,
    getMyProfile,
    getUserProfile
} from '../feed/api.js';
import { createAvatar, primeAvatar } from '../feed/avatars.js';
import {
    displayName,
    formatCount,
    loginHandle,
    userPageURL
} from '../feed/format.js';
import { showToast } from '../feed/ui.js';

const PAGE_SIZE = 20;

const KINDS = {
    followers: {
        title: 'Подписчики',
        load: getFollowers
    },
    following: {
        title: 'Подписки',
        load: getFollowing
    }
};

const kind = document.body.dataset.connectionsKind === 'following'
    ? 'following'
    : 'followers';
const config = KINDS[kind];

const elements = {
    status: document.getElementById('connections-status'),
    card: document.getElementById('connections-card'),
    title: document.getElementById('connections-title'),
    subtitle: document.getElementById('connections-subtitle'),
    profileLink: document.getElementById('connections-profile-link'),
    followersTab: document.getElementById('followers-tab'),
    followingTab: document.getElementById('following-tab'),
    followersTabCount: document.getElementById('followers-tab-count'),
    followingTabCount: document.getElementById('following-tab-count'),
    list: document.getElementById('connections-list'),
    empty: document.getElementById('connections-empty'),
    emptyTitle: document.getElementById('connections-empty-title'),
    emptyText: document.getElementById('connections-empty-text'),
    loading: document.getElementById('connections-loading'),
    end: document.getElementById('connections-end'),
    loadMore: document.getElementById('load-more'),
    sentinel: document.getElementById('connections-sentinel'),
    template: document.getElementById('connection-template')
};

const state = {
    currentUser: null,
    profile: null,
    nextCursor: null,
    loading: false,
    exhausted: false,
    autoLoadPaused: false,
    initialError: '',
    count: 0
};

init().catch(error => {
    console.error('connections page init failed', error);
    showStatus(describeError(error), { error: true, retry: () => window.location.reload() });
});

async function init() {
    bindEvents();
    setupInfiniteScroll();

    await loadCurrentUser();
    await loadTargetProfile();
    await loadConnections({ reset: true });
}

function bindEvents() {
    elements.loadMore.addEventListener('click', () => {
        state.autoLoadPaused = false;
        loadConnections();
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

async function loadTargetProfile() {
    showStatus('Загрузка…');

    const targetID = readTargetID()
        || (state.currentUser && state.currentUser.id)
        || window.auth.getUserID();

    if (!targetID) {
        showStatus('Не удалось определить пользователя.', {
            error: true,
            retry: () => window.location.reload()
        });
        return;
    }

    try {
        const profile = await getUserProfile(targetID);
        if (!profile || !profile.id) {
            throw new Error('Пользователь не найден.');
        }

        state.profile = profile;
        renderHeader();
        hideStatus();
    } catch (error) {
        showStatus(describeError(error), {
            error: true,
            retry: () => window.location.reload()
        });
    }
}

function renderHeader() {
    const profile = state.profile;
    const name = displayName(profile);

    elements.card.hidden = false;
    elements.title.textContent = config.title;
    elements.subtitle.textContent = subtitleText(profile, name);
    elements.profileLink.href = userPageURL(profile.id);

    elements.followersTabCount.textContent = formatCount(profile.followers_count);
    elements.followingTabCount.textContent = formatCount(profile.following_count);

    const query = readTargetID()
        ? `?id=${encodeURIComponent(readTargetID())}`
        : '';
    elements.followersTab.href = `/followers.html${query}`;
    elements.followingTab.href = `/following.html${query}`;

    const isFollowers = kind === 'followers';
    setActiveTab(elements.followersTab, isFollowers);
    setActiveTab(elements.followingTab, !isFollowers);

    document.title = `${config.title} — iNet`;
}

function subtitleText(profile, name) {
    const isSelf = Boolean(profile.is_me);

    if (kind === 'followers') {
        return isSelf
            ? 'Люди, которые на вас подписаны.'
            : `Подписчики пользователя ${name}.`;
    }

    return isSelf
        ? 'Люди, на которых вы подписаны.'
        : `Подписки пользователя ${name}.`;
}

function setActiveTab(tab, active) {
    tab.classList.toggle('is-active', active);
    if (active) {
        tab.setAttribute('aria-current', 'page');
    } else {
        tab.removeAttribute('aria-current');
    }
}

async function loadConnections({ reset = false } = {}) {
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
        elements.list.replaceChildren();
        hideStatus();
    }

    updateChrome();

    try {
        const data = await config.load(state.profile.id, {
            from: reset ? null : state.nextCursor,
            count: PAGE_SIZE
        });
        const users = data && Array.isArray(data.users) ? data.users : [];

        users.forEach(renderUser);

        state.nextCursor = (data && data.next_cursor) || null;
        state.exhausted = !state.nextCursor;
        state.initialError = '';
        hideStatus();
    } catch (error) {
        const message = describeError(error);

        if (reset) {
            state.initialError = message;
            showStatus(message, {
                error: true,
                retry: () => loadConnections({ reset: true })
            });
        } else {
            state.autoLoadPaused = true;
            showStatus(message, {
                error: true,
                retry: () => {
                    state.autoLoadPaused = false;
                    loadConnections();
                }
            });
        }

        showToast(message, 'error');
    } finally {
        state.loading = false;
        updateChrome();
        window.requestAnimationFrame(maybeAutoLoad);
    }
}

function renderUser(user) {
    if (!user || !user.id) {
        return;
    }

    const userID = String(user.id);
    if (elements.list.querySelector(`[data-user-id="${userID}"]`)) {
        return;
    }

    const name = displayName(user);
    const row = elements.template.content.firstElementChild.cloneNode(true);
    row.href = userPageURL(userID);
    row.dataset.userId = userID;

    row.querySelector('.connection-name').textContent = name;
    row.querySelector('.connection-login').textContent = loginHandle(user.login);
    row.querySelector('.connection-avatar-slot').replaceWith(
        createAvatar(userID, name, 'connection-avatar')
    );

    elements.list.appendChild(row);
    state.count++;
}

function maybeAutoLoad() {
    if (state.loading || state.exhausted || state.autoLoadPaused) {
        return;
    }

    const rect = elements.sentinel.getBoundingClientRect();
    if (rect.top <= window.innerHeight + 600) {
        loadConnections();
    }
}

function updateChrome() {
    const showEmpty = Boolean(state.profile)
        && state.exhausted
        && state.count === 0
        && !state.loading
        && !state.initialError;

    elements.empty.hidden = !showEmpty;
    if (showEmpty) {
        renderEmptyCopy();
    }

    elements.loading.hidden = !state.loading;
    elements.end.hidden = state.loading
        || !state.exhausted
        || state.count === 0;

    const showMore = !state.loading && !state.exhausted && state.count > 0;
    elements.loadMore.hidden = !showMore;
    elements.loadMore.disabled = state.loading;
    elements.loadMore.textContent = state.autoLoadPaused ? 'Повторить' : 'Показать ещё';
}

function renderEmptyCopy() {
    const isSelf = Boolean(state.profile && state.profile.is_me);

    if (kind === 'followers') {
        elements.emptyTitle.textContent = isSelf
            ? 'У вас пока нет подписчиков'
            : 'Подписчиков пока нет';
        elements.emptyText.textContent = isSelf
            ? 'Когда кто-то подпишется на вас, он появится здесь.'
            : 'Пока никто не подписался на этого пользователя.';
        return;
    }

    elements.emptyTitle.textContent = isSelf
        ? 'Вы пока ни на кого не подписаны'
        : 'Подписок пока нет';
    elements.emptyText.textContent = isSelf
        ? 'Подписки появятся здесь после того, как вы подпишетесь на кого-нибудь.'
        : 'Пользователь пока ни на кого не подписан.';
}

function showStatus(message, { error = false, retry = null } = {}) {
    elements.status.hidden = false;
    elements.status.className = `feed-status${error ? ' error' : ''}`;
    elements.status.replaceChildren(document.createTextNode(message));

    if (retry) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'secondary-btn';
        button.textContent = 'Повторить';
        button.addEventListener('click', () => {
            hideStatus();
            retry();
        });
        elements.status.appendChild(button);
    }
}

function hideStatus() {
    elements.status.hidden = true;
    elements.status.className = 'feed-status';
    elements.status.replaceChildren();
}

function readTargetID() {
    return (new URLSearchParams(window.location.search).get('id') || '').trim();
}
