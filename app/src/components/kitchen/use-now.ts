import { useCallback, useEffect, useState } from 'react';

/** Re-render every `ms` (default 30 s) so "age in minutes" labels stay current. */
export function useNow(ms = 30_000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

/**
 * Pull-to-refresh state that only spins for a user-initiated pull (not for
 * background reloads triggered by live events).
 */
export function usePullRefresh(reload: () => Promise<void>) {
  const [refreshing, setRefreshing] = useState(false);
  const onRefresh = useCallback(async () => {
    setRefreshing(true);
    try {
      await reload();
    } finally {
      setRefreshing(false);
    }
  }, [reload]);
  return { refreshing, onRefresh: () => void onRefresh() };
}
