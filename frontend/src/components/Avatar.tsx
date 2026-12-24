import { useEffect, useState, useSyncExternalStore } from 'react';
import type { CSSProperties } from 'react';
import {
    getAvatarURL,
    requestAvatar,
    subscribeAvatarStore,
} from '../lib/avatarStore';
import { avatarColor, firstLetter } from '../lib/format';

interface AvatarProps {
    userID?: string | number | null;
    label?: string | null;
    className?: string;
    style?: CSSProperties;
    variant?: 'feed' | 'chat';
}

export function Avatar({
    userID,
    label,
    className = '',
    style,
    variant = 'feed',
}: AvatarProps) {
    const normalizedLabel = (label || '').trim();
    const normalizedUserID = userID ? String(userID) : '';
    const initial = firstLetter(normalizedLabel);
    const colorSeed = normalizedUserID || normalizedLabel;

    const cachedURL = useSyncExternalStore(
        subscribeAvatarStore,
        () => getAvatarURL(normalizedUserID || null),
    );
    const [failedURL, setFailedURL] = useState<string | null>(null);

    useEffect(() => {
        if (normalizedUserID) {
            requestAvatar(normalizedUserID);
        }
    }, [normalizedUserID]);

    const url = normalizedUserID && cachedURL && failedURL !== cachedURL ? cachedURL : null;
    const classes = variant === 'feed'
        ? (className ? `avatar ${className}` : 'avatar')
        : className;

    const mergedStyle: CSSProperties = { ...style };
    if (colorSeed) {
        mergedStyle.backgroundColor = avatarColor(colorSeed);
    }

    return (
        <div
            className={classes}
            style={mergedStyle}
            aria-hidden="true"
            title={normalizedLabel || undefined}
            data-initial={initial}
            data-avatar-user-id={normalizedUserID || undefined}
        >
            {url ? (
                <img
                    src={url}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    draggable={false}
                    onError={() => setFailedURL(url)}
                />
            ) : initial}
        </div>
    );
}
