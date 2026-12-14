import { StyleSheet, Text, View } from 'react-native';

import { placeLabel } from '@/components/kitchen/place';
import { REQUEST_ICON, requestTitle } from '@/components/tasks/request-meta';
import { Badge, Button, C, Card, Icon, label, REQUEST_COLORS, Row } from '@/components/ui';
import { minutesSince } from '@/lib/dates';
import { REQUEST_TRANSITIONS, type RequestStatus, type ServiceRequest } from '@/lib/types';

const ACTION_LABEL: Partial<Record<RequestStatus, string>> = { in_progress: 'Start', done: 'Done' };

function ageText(ts: string): string {
  const m = minutesSince(ts);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  return h < 24 ? `${h} h ${m % 60} min ago` : `${Math.floor(h / 24)} d ago`;
}

type Props = {
  req: ServiceRequest;
  busy: boolean;
  /** Null when the user may only view. */
  onMove: ((to: RequestStatus) => void) | null;
};

export function RequestCard({ req, busy, onMove }: Props) {
  const checkout = req.type === 'checkout_clean';
  const actions = req.status === 'done' ? [] : (REQUEST_TRANSITIONS[req.status] ?? []);
  return (
    <Card style={{ ...styles.card, borderLeftColor: REQUEST_COLORS[req.status], ...(checkout ? styles.checkout : null) }}>
      <Row style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
        <View style={{ flexShrink: 1, gap: 2 }}>
          <Text style={styles.place}>{placeLabel(req, 'General')}</Text>
          <Row style={{ gap: 6 }}>
            <Icon name={REQUEST_ICON[req.type]} size={16} color={C.text} />
            <Text style={styles.type}>{requestTitle(req.type)}</Text>
          </Row>
        </View>
        <View style={{ alignItems: 'flex-end', gap: 4 }}>
          <Badge text={label(req.status)} color={REQUEST_COLORS[req.status]} />
          <Text style={styles.meta}>{ageText(req.createdAt)}</Text>
        </View>
      </Row>
      {req.note ? <Text style={styles.note}>“{req.note}”</Text> : null}
      {req.assignedName ? (
        <Row style={{ gap: 4 }}>
          <Icon name="person-outline" size={13} />
          <Text style={styles.meta}>{req.assignedName}</Text>
        </Row>
      ) : null}
      {onMove && actions.length > 0 && (
        <Row style={{ flexWrap: 'wrap', marginTop: 4 }}>
          {actions.map((to) => (
            <View key={to} style={{ flexGrow: 1 }}>
              <Button
                title={ACTION_LABEL[to] ?? label(to)}
                variant={to === 'done' && actions.length > 1 ? 'secondary' : 'primary'}
                busy={busy}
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
  card: { borderLeftWidth: 6, gap: 8 },
  checkout: { backgroundColor: '#FFFAEB', borderColor: '#F79009' },
  place: { fontSize: 22, fontWeight: '800', color: C.text },
  type: { fontSize: 18, fontWeight: '600', color: C.text },
  meta: { fontSize: 14, color: C.muted },
  note: { fontSize: 16, color: C.text, backgroundColor: '#F2F4F7', borderRadius: 8, padding: 8 },
});
