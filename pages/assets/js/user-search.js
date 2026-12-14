import { describeError, getUserProfileByLogin } from './feed/api.js';

// Переиспользуемая плашка поиска пользователя по логину.
// Использование на странице: <user-search></user-search>.

const SEARCHING_TEXT = 'Ищем…';

const SEARCH_TEMPLATE = `
    <form class="feed-search" role="search" novalidate>
        <svg class="feed-search-icon" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="11" cy="11" r="7" />
            <path d="m16.5 16.5 4 4" />
        </svg>
        <input class="feed-search-input" type="search" maxlength="20" autocomplete="off"
            placeholder="Логин" aria-label="Логин пользователя">
        <button type="submit" class="feed-search-btn">Найти</button>
        <div class="user-search-status" role="status" hidden></div>
    </form>
`;

class UserSearch extends HTMLElement {
    connectedCallback() {
        if (this.form) {
            return;
        }

        this.innerHTML = SEARCH_TEMPLATE;

        this.form = this.querySelector('.feed-search');
        this.input = this.querySelector('.feed-search-input');
        this.button = this.querySelector('.feed-search-btn');
        this.status = this.querySelector('.user-search-status');
        this.busy = false;

        this.form.addEventListener('submit', event => this.onSubmit(event));
        this.input.addEventListener('input', () => this.hideStatus());
    }

    async onSubmit(event) {
        event.preventDefault();

        if (this.busy) {
            return;
        }

        const query = this.input.value.trim().replace(/^@+/, '');
        if (!query) {
            this.showStatus('Введите логин.', true);
            this.input.focus();
            return;
        }

        this.busy = true;
        this.button.disabled = true;
        this.input.disabled = true;
        this.showStatus(SEARCHING_TEXT, false);

        try {
            const profile = await getUserProfileByLogin(query);
            if (!profile || !profile.id) {
                this.showStatus('Пользователь с таким логином не найден.', true);
                this.input.focus();
                return;
            }

            window.location.href = `/user.html?id=${encodeURIComponent(profile.id)}`;
        } catch (error) {
            if (error && error.status === 404) {
                this.showStatus('Пользователь с таким логином не найден.', true);
                this.input.focus();
            } else {
                this.showStatus(describeError(error), true);
            }
        } finally {
            this.busy = false;
            this.button.disabled = false;
            this.input.disabled = false;
        }
    }

    showStatus(message, isError) {
        this.status.hidden = false;
        this.status.textContent = message;
        this.status.className = isError
            ? 'user-search-status error'
            : 'user-search-status';
    }

    hideStatus() {
        if (this.status.textContent === SEARCHING_TEXT) {
            return;
        }

        this.status.hidden = true;
        this.status.textContent = '';
        this.status.className = 'user-search-status';
    }
}

if (!customElements.get('user-search')) {
    customElements.define('user-search', UserSearch);
}
