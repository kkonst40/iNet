import { createContext, useContext, useEffect, useState } from 'react';
import type { ReactNode } from 'react';

const NowContext = createContext<number>(Date.now());

export function NowProvider({ children }: { children: ReactNode }) {
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        const interval = window.setInterval(() => setNow(Date.now()), 60_000);
        const onVisibilityChange = () => {
            if (!document.hidden) {
                setNow(Date.now());
            }
        };
        document.addEventListener('visibilitychange', onVisibilityChange);
        return () => {
            window.clearInterval(interval);
            document.removeEventListener('visibilitychange', onVisibilityChange);
        };
    }, []);

    return <NowContext.Provider value={now}>{children}</NowContext.Provider>;
}

export function useNow(): number {
    return useContext(NowContext);
}
