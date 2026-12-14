import { useEffect, useRef } from 'react';

/** Re-run `reload` when a parent's pull-to-refresh bumps `tick` (not on mount — useFetch already loads). */
export function useRefreshTick(tick: number, reload: () => unknown) {
  const last = useRef(tick);
  useEffect(() => {
    if (last.current === tick) return;
    last.current = tick;
    void reload();
  }, [tick, reload]);
}
