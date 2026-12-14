import { useCallback, useState, type Dispatch, type SetStateAction } from 'react';

import { api, ApiError } from '@/lib/api';

type Item<S extends string> = { id: number; status: S };

type Options<S extends string, T extends Item<S>> = {
  /** PATCH path for one item. */
  path: (id: number) => string;
  setData: Dispatch<SetStateAction<T[] | undefined>>;
  reload: () => Promise<void>;
  notify: (message: string) => void;
  /** "Order" / "Request" — used in messages. */
  noun: string;
  /** Whether an item stays in the list after its status changes (e.g. KOT hides delivered). */
  keep?: (item: T) => boolean;
};

/**
 * Optimistic compare-and-set status change: PATCH {from, to, ...body}. On 409
 * (someone else moved it) or any error the list is re-fetched and the user told.
 */
export function useCasMove<S extends string, T extends Item<S>>({
  path,
  setData,
  reload,
  notify,
  noun,
  keep = () => true,
}: Options<S, T>) {
  const [busy, setBusy] = useState<ReadonlySet<number>>(() => new Set());

  const move = useCallback(
    async (item: T, to: S, extra: { body?: Record<string, unknown>; optimistic?: Partial<T> } = {}) => {
      setBusy((s) => new Set(s).add(item.id));
      const apply = (list: T[] | undefined, next: T) =>
        list?.flatMap((x) => (x.id !== item.id ? [x] : keep(next) ? [next] : []));
      setData((list) => apply(list, { ...item, ...extra.optimistic, status: to }));
      try {
        const saved = await api.patch<T>(path(item.id), { from: item.status, to, ...extra.body });
        setData((list) => apply(list, saved));
      } catch (e) {
        if (e instanceof ApiError && e.isConflict)
          notify(`${noun} #${item.id} was already changed by someone else — refreshed.`);
        else notify(`Could not update ${noun.toLowerCase()} #${item.id}: ${e instanceof Error ? e.message : String(e)}`);
        await reload();
      } finally {
        setBusy((s) => {
          const n = new Set(s);
          n.delete(item.id);
          return n;
        });
      }
    },
    [path, setData, reload, notify, noun, keep],
  );

  return { move, busy };
}
