// Левая панель навигации, общая для страниц чатов, ленты и профиля.
// Использование на странице: <site-nav></site-nav>.

const ICONS = {
    chats: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M21 11.5a8.4 8.4 0 0 1-8.5 8.3 9 9 0 0 1-3.6-.7L4 21l1.6-4.2A8 8 0 0 1 4 11.5 8.4 8.4 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
        </svg>`,
    feed: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 5h16v14H4z" />
            <path d="M8 9h8M8 13h5" />
        </svg>`,
    profile: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="8" r="3.2" />
            <path d="M5 20c.7-3.5 3.2-5.3 7-5.3s6.3 1.8 7 5.3" />
        </svg>`,
    following: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="9" cy="8" r="3" />
            <path d="M3.5 19c.6-3.1 2.6-4.8 5.5-4.8 1.5 0 2.8.5 3.7 1.4" />
            <path d="m15 16 2 2 4-4" />
        </svg>`,
    followers: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="9" cy="8" r="3" />
            <path d="M3.5 19c.6-3.1 2.6-4.8 5.5-4.8s4.9 1.7 5.5 4.8" />
            <circle cx="17" cy="8.5" r="2.4" />
            <path d="M16 14.2c2.4.3 3.8 1.8 4.3 4.3" />
        </svg>`,
    settings: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
            <circle cx="15" cy="7" r="2" />
            <circle cx="9" cy="17" r="2" />
        </svg>`,
    logout: `
        <svg class="site-nav-icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M10 5H6v14h4" />
            <path d="m14 8 4 4-4 4M18 12H9" />
        </svg>`
};

const NAV_SECTIONS = [
    [
        { key: 'chats', href: '/chat.html', label: 'Чаты', icon: 'chats' },
        { key: 'feed', href: '/feed.html', label: 'Лента', icon: 'feed' }
    ],
    [
        { key: 'profile', href: '/user.html', label: 'Мой профиль', icon: 'profile' },
        { key: 'following', href: '/following.html', label: 'Подписки', icon: 'following' },
        { key: 'followers', href: '/followers.html', label: 'Подписчики', icon: 'followers' },
        { key: 'settings', href: '/profile.html', label: 'Настройки профиля', icon: 'settings' }
    ]
];

const PAGE_KEYS = {
    '/chat.html': 'chats',
    '/feed.html': 'feed',
    '/user.html': 'profile',
    '/following.html': 'following',
    '/followers.html': 'followers',
    '/profile.html': 'settings'
};

function renderLink(item) {
    return `
        <a class="site-nav-link" data-nav="${item.key}" href="${item.href}" title="${item.label}">
            ${ICONS[item.icon]}
            <span class="site-nav-label">${item.label}</span>
        </a>`;
}

function navMarkup() {
    const links = NAV_SECTIONS
        .map(section => section.map(renderLink).join(''))
        .join('<div class="site-nav-divider" aria-hidden="true"></div>');

    return `
        <aside class="site-nav" aria-label="Навигация сайта">
            <a class="site-nav-brand" href="/feed.html" aria-label="iNet — лента">
                <span class="site-nav-brand-mark" aria-hidden="true">i</span>
                <span class="site-nav-brand-text">Net</span>
            </a>

            <a class="site-nav-user" href="/user.html" title="Мой профиль">
                <span class="site-nav-avatar" aria-hidden="true">?</span>
                <span class="site-nav-user-text">
                    <span class="site-nav-user-name">Профиль</span>
                    <span class="site-nav-user-login"></span>
                </span>
            </a>

            <nav class="site-nav-links" aria-label="Основная навигация">
                ${links}
            </nav>

            <button class="site-nav-logout" type="button" title="Выйти из аккаунта">
                ${ICONS.logout}
                <span class="site-nav-label">Выйти</span>
            </button>
        </aside>`;
}

class SiteNav extends HTMLElement {
    connectedCallback() {
        if (this.initialized) {
            return;
        }
        this.initialized = true;

        this.innerHTML = navMarkup();
        this.links = Array.from(this.querySelectorAll('.site-nav-link'));
        this.profileLink = this.querySelector('[data-nav="profile"]');
        this.userLink = this.querySelector('.site-nav-user');
        this.logoutButton = this.querySelector('.site-nav-logout');
        this.avatarSlot = this.querySelector('.site-nav-avatar');
        this.nameSlot = this.querySelector('.site-nav-user-name');
        this.loginSlot = this.querySelector('.site-nav-user-login');
        this.pageKey = PAGE_KEYS[window.location.pathname] || '';

        this.logoutButton.addEventListener('click', () => this.logout());
        window.addEventListener('profile:updated', event => {
            if (event.detail && event.detail.id) {
                this.applyProfile(event.detail);
            }
        });

        this.updateIdentity({
            id: window.auth ? window.auth.getUserID() : null,
            login: window.auth ? window.auth.getUserName() : ''
        });
        this.updateActive(null);
        this.loadProfile();
    }

    async loadProfile() {
        if (!window.auth) {
            return;
        }

        try {
            const response = await window.auth.apiFetch('/api/profile/me');
            if (!response.ok) {
                return;
            }

            const profile = await response.json();
            if (profile && profile.id) {
                this.applyProfile(profile);
            }
        } catch (error) {
            console.warn('site nav: current profile load failed', error);
        }
    }

    applyProfile(profile) {
        this.profile = profile;
        this.updateIdentity(profile);
        this.updateActive(profile);
    }

    updateIdentity(profile) {
        const login = profile.login || '';
        const name = profile.nickname || login || 'Профиль';
        const userHref = profile.id
            ? `/user.html?id=${encodeURIComponent(profile.id)}`
            : '/user.html';

        this.nameSlot.textContent = name;
        this.loginSlot.textContent = login ? `@${login}` : '';
        this.userLink.href = userHref;
        this.profileLink.href = userHref;
        this.userLink.title = `Мой профиль: ${name}`;
        this.renderAvatar(profile, name);
    }

    renderAvatar(profile, name) {
        const initial = firstLetter(name);
        const seed = String(profile.id || profile.login || name);

        this.avatarSlot.replaceChildren();
        this.avatarSlot.style.backgroundColor = avatarColor(seed);
        this.avatarSlot.title = name;

        if (!profile.avatar_url) {
            this.avatarSlot.textContent = initial;
            return;
        }

        const image = document.createElement('img');
        image.src = profile.avatar_url;
        image.alt = '';
        image.loading = 'lazy';
        image.decoding = 'async';
        image.draggable = false;
        image.addEventListener('error', () => {
            image.remove();
            this.avatarSlot.textContent = initial;
        });
        this.avatarSlot.appendChild(image);
    }

    updateActive(profile) {
        let activeKey = this.pageKey;
        const targetID = new URLSearchParams(window.location.search).get('id');

        if (targetID && profile && profile.id
            && ['profile', 'following', 'followers'].includes(activeKey)
            && targetID !== String(profile.id)) {
            activeKey = '';
        }

        this.links.forEach(link => {
            const active = link.dataset.nav === activeKey;
            link.classList.toggle('is-active', active);
            if (active) {
                link.setAttribute('aria-current', 'page');
            } else {
                link.removeAttribute('aria-current');
            }
        });
    }

    async logout() {
        if (!window.confirm('Выйти из аккаунта?')) {
            return;
        }

        try {
            await window.auth.logout(localStorage.getItem('device_id'));
        } catch (error) {
            console.warn('logout failed', error);
        }

        window.location.href = '/login.html';
    }
}

function firstLetter(value) {
    const chars = Array.from(value || '');
    return chars.length > 0 ? chars[0].toUpperCase() : '?';
}

function avatarColor(seed) {
    let hash = 0;
    for (const char of seed) {
        hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }

    return `hsl(${hash % 360} 48% 47%)`;
}

if (!customElements.get('site-nav')) {
    customElements.define('site-nav', SiteNav);
}
