import { StyleSheet, Text, View } from 'react-native';

import { placeLabel } from '@/components/kitchen/place';
import { Badge, Button, C, Card, label, ORDER_COLORS, Row } from '@/components/ui';
import { minutesSince } from '@/lib/dates';
import { ORDER_TRANSITIONS, type Order, type OrderStatus } from '@/lib/types';

/** Tickets older than this (minutes) are shown in red. */
export const LATE_AFTER_MIN = 15;

/** Button text per target status (registry; order follows ORDER_TRANSITIONS). */
const ACTION_LABEL: Partial<Record<OrderStatus, string>> = {
  preparing: 'Start',
  ready: 'Ready',
  delivered: 'Delivered',
  cancelled: 'Cancel',
};

type Props = {
  order: Order;
  busy: boolean;
  /** Null when the user may only view (no PATCH permission). */
  onMove: ((to: OrderStatus) => void) | null;
};

/** One Kitchen Order Ticket, readable from across the kitchen. */
export function TicketCard({ order, busy, onMove }: Props) {
  const age = minutesSince(order.createdAt);
  const late = age > LATE_AFTER_MIN;
  const actions = ORDER_TRANSITIONS[order.status] ?? [];
  return (
    <Card style={{ ...styles.card, borderLeftColor: ORDER_COLORS[order.status] }}>
      <Row style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
        <View style={{ flexShrink: 1 }}>
          <Text style={styles.place}>{placeLabel(order)}</Text>
          <Text style={styles.meta}>Order #{order.id}</Text>
        </View>
        <View style={{ alignItems: 'flex-end', gap: 4 }}>
          <Text style={[styles.age, late && { color: C.danger }]}>{age} min</Text>
          <Badge text={label(order.status)} color={ORDER_COLORS[order.status]} />
        </View>
      </Row>
      <View style={{ gap: 2 }}>
        {order.items.map((it, i) => (
          <Text key={`${it.menuItemId}-${i}`} style={styles.item}>
            <Text style={{ fontWeight: '800' }}>{it.qty} ×</Text> {it.name}
          </Text>
        ))}
      </View>
      {order.note ? (
        <View style={styles.note}>
          <Text style={styles.noteText}>Note: {order.note}</Text>
        </View>
      ) : null}
      {onMove && actions.length > 0 && (
        <Row style={{ flexWrap: 'wrap', marginTop: 4 }}>
          {actions.map((to) => (
            <View key={to} style={to === 'cancelled' ? undefined : { flexGrow: 1 }}>
              <Button
                title={ACTION_LABEL[to] ?? label(to)}
                variant={to === 'cancelled' ? 'secondary' : 'primary'}
                busy={busy && to !== 'cancelled'}
                disabled={busy}
                onPress={() => onMove(to)}
              />
            </View>
          ))}
        </Row>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: { borderLeftWidth: 6, gap: 10 },
  place: { fontSize: 26, fontWeight: '800', color: C.text },
  meta: { fontSize: 14, color: C.muted },
  age: { fontSize: 18, fontWeight: '700', color: C.muted },
  item: { fontSize: 21, color: C.text, lineHeight: 30 },
  note: { backgroundColor: '#FEF0C7', borderColor: '#F79009', borderWidth: 1, borderRadius: 8, padding: 8 },
  noteText: { fontSize: 17, fontWeight: '700', color: '#7A2E0E' },
});
