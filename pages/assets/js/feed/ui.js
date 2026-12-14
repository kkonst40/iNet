const toastElement = document.getElementById('toast');
let toastTimer = null;

export function showToast(message, kind = '') {
    if (!toastElement) {
        return;
    }

    toastElement.textContent = message;
    toastElement.className = `toast visible${kind ? ` ${kind}` : ''}`;

    if (toastTimer) {
        window.clearTimeout(toastTimer);
    }

    toastTimer = window.setTimeout(() => {
        toastElement.classList.remove('visible');
        toastTimer = null;
    }, 3200);
}

export function setStatus(element, text, kind = '') {
    if (!element) {
        return;
    }

    element.textContent = text;
    element.classList.add('inline-status');
    element.classList.remove('success', 'error', 'pending');

    if (kind) {
        element.classList.add(kind);
    }
}

export function autoGrow(element, maxHeight) {
    element.style.height = 'auto';
    element.style.height = `${Math.min(element.scrollHeight, maxHeight)}px`;
}

export function replaceChildren(element, children) {
    element.replaceChildren(...children);
}
