// Kitchen Order Ticket board: live list of active orders (new → preparing → ready).
import { useCallback, useMemo, useState } from 'react';
import { StyleSheet, Text, useWindowDimensions, View } from 'react-native';

import { confirmAsync } from '@/components/kitchen/confirm';
import { NewOrderBanner } from '@/components/kitchen/new-order-banner';
import { placeLabel } from '@/components/kitchen/place';
import { TicketCard } from '@/components/kitchen/ticket-card';
import { Toast, useToast } from '@/components/kitchen/toast';
import { useCasMove } from '@/components/kitchen/use-cas-move';
import { useNow, usePullRefresh } from '@/components/kitchen/use-now';
import { useOrderAlert } from '@/components/kitchen/use-order-alert';
import { Button, C, Chips, Empty, ErrorText, label, Loading, ORDER_COLORS, Row, Screen } from '@/components/ui';
import { useAuth } from '@/lib/auth';
import { useLive } from '@/lib/live';
import { useFetch } from '@/lib/use-fetch';
import type { LiveEvent, Order, OrderStatus } from '@/lib/types';

/** Board columns = the "active" scope of GET /api/orders. */
const COLUMNS = ['new', 'preparing', 'ready'] as const satisfies readonly OrderStatus[];
type Column = (typeof COLUMNS)[number];
const FILTERS = ['all', ...COLUMNS] as const;
type Filter = (typeof FILTERS)[number];

const isActive = (o: Order): boolean => (COLUMNS as readonly OrderStatus[]).includes(o.status);
const RELOAD_ON = new Set(['order.created', 'order.status', 'reconnect']);
const WIDE_MIN = 700;

export default function KotScreen() {
  const { can } = useAuth();
  const canAct = can('kitchen');
  const { width } = useWindowDimensions();
  const wide = width >= WIDE_MIN;

  const { data, error, loading, reload, setData } = useFetch<Order[]>('/api/orders?scope=active');
  const pull = usePullRefresh(reload);
  const toast = useToast();
  const alert = useOrderAlert();
  useNow(30_000); // keep ticket ages fresh
  const [filter, setFilter] = useState<Filter>('all');

  const { move, busy } = useCasMove<OrderStatus, Order>({
    path: useCallback((id: number) => `/api/orders/${id}`, []),
    setData,
    reload,
    notify: toast.show,
    noun: 'Order',
    keep: isActive,
  });

  useLive(['orders'], (e: LiveEvent) => {
    if (e.type === 'order.created') alert.trigger();
    if (RELOAD_ON.has(e.type)) void reload();
  });

  const columns = useMemo(() => {
    const by: Record<Column, Order[]> = { new: [], preparing: [], ready: [] };
    for (const o of data ?? []) if (isActive(o)) by[o.status as Column].push(o);
    for (const c of COLUMNS) by[c].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
    return by;
  }, [data]);

  const onMove = async (order: Order, to: OrderStatus) => {
    if (to === 'cancelled') {
      const ok = await confirmAsync(
        'Cancel order?',
        `Cancel order #${order.id} for ${placeLabel(order)}? This cannot be undone.`,
        'Cancel order',
      );
      if (!ok) return;
    }
    await move(order, to);
  };

  const renderColumn = (c: Column) => (
    <View key={c} style={wide ? styles.column : styles.section}>
      <Row>
        <View style={[styles.dot, { backgroundColor: ORDER_COLORS[c] }]} />
        <Text style={styles.colTitle}>
          {label(c)} ({columns[c].length})
        </Text>
      </Row>
      {columns[c].length === 0 ? (
        <Text style={styles.none}>No {c} orders</Text>
      ) : (
        columns[c].map((o) => (
          <TicketCard
            key={o.id}
            order={o}
            busy={busy.has(o.id)}
            onMove={canAct ? (to) => void onMove(o, to) : null}
          />
        ))
      )}
    </View>
  );

  const shown: readonly Column[] = wide || filter === 'all' ? COLUMNS : [filter];

  return (
    <View style={{ flex: 1 }}>
      <Screen refreshing={pull.refreshing} onRefresh={pull.onRefresh}>
        <NewOrderBanner count={alert.unseen} onPress={alert.acknowledge} />
        {!alert.soundOn && <Button title="Enable sound for new orders" onPress={alert.enableSound} />}
        <ErrorText error={error} />
        {!wide && (
          <Chips
            options={FILTERS}
            value={filter}
            onChange={setFilter}
            format={(f) => (f === 'all' ? `All (${data?.length ?? 0})` : `${label(f)} (${columns[f].length})`)}
          />
        )}
        {!data && loading ? (
          <Loading />
        ) : data && data.length === 0 ? (
          <Empty text="No active orders. New orders appear here automatically." />
        ) : (
          <View style={wide ? styles.board : { gap: 16 }}>{shown.map(renderColumn)}</View>
        )}
      </Screen>
      <Toast text={toast.text} onPress={toast.hide} />
    </View>
  );
}

const styles = StyleSheet.create({
  board: { flexDirection: 'row', gap: 12, alignItems: 'flex-start' },
  column: { flex: 1, gap: 10, minWidth: 0 },
  section: { gap: 10 },
  colTitle: { fontSize: 20, fontWeight: '800', color: C.text },
  dot: { width: 14, height: 14, borderRadius: 7 },
  none: { color: C.muted, fontSize: 15, paddingVertical: 8 },
});
