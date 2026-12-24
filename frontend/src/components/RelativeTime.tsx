import { formatDateTime, formatRelativeTime } from '../lib/format';
import { useNow } from '../lib/time';

export function RelativeTime({
    isoTime,
    className,
}: {
    isoTime?: string | null;
    className?: string;
}) {
    const now = useNow();
    const value = isoTime || '';
    return (
        <time
            className={className}
            dateTime={value}
            title={formatDateTime(value)}
            data-iso-time={value}
        >
            {formatRelativeTime(value, now)}
        </time>
    );
}
