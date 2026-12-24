import { useLayoutEffect } from 'react';

// Each page of the old static client loaded its own CSS files, so body rules
// from unrelated pages never mixed. The React app keeps that isolation by
// mounting the current page's stylesheet set in a single style element.
export function usePageStyles(styles: string[]): void {
    useLayoutEffect(() => {
        const element = document.createElement('style');
        element.dataset.pageStyles = 'true';
        element.textContent = styles.join('\n');
        document.head.appendChild(element);
        return () => {
            element.remove();
        };
    }, [styles]);
}

export function useDocumentTitle(title: string): void {
    useLayoutEffect(() => {
        document.title = title;
    }, [title]);
}

export function useBodyClass(className: string | null): void {
    useLayoutEffect(() => {
        if (!className) {
            return;
        }
        document.body.classList.add(className);
        return () => {
            document.body.classList.remove(className);
        };
    }, [className]);
}
