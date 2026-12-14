// Housekeeping task routing: live list of service requests (guest QR, front desk, checkout cleans).
import * as Haptics from 'expo-haptics';
import { useCallback, useMemo, useState } from 'react';
import { StyleSheet, useWindowDimensions, View } from 'react-native';

import { Sheet } from '@/components/kitchen/sheet';
import { Toast, useToast } from '@/components/kitchen/toast';
import { useCasMove } from '@/components/kitchen/use-cas-move';
import { useNow, usePullRefresh } from '@/components/kitchen/use-now';
import { RaiseRequestForm } from '@/components/tasks/raise-request-form';
import { RequestCard } from '@/components/tasks/request-card';
import { sortRequests } from '@/components/tasks/request-meta';
import { Button, Chips, Empty, ErrorText, Loading, Row, Screen } from '@/components/ui';
import { useAuth } from '@/lib/auth';
import { useLive } from '@/lib/live';
import type { LiveEvent, RequestStatus, ServiceRequest } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

const SCOPES = ['open', 'today'] as const;
type Scope = (typeof SCOPES)[number];
const SCOPE_LABEL: Record<Scope, string> = { open: 'Open', today: 'Today (incl. done)' };
const RELOAD_ON = new Set(['request.created', 'request.status', 'reconnect']);
const WIDE_MIN = 700;

export default function TasksScreen() {
  const { can, staff } = useAuth();
  const canAct = can('housekeeping');
  const canRaise = can('frontdesk');
  const wide = useWindowDimensions().width >= WIDE_MIN;

  const [scope, setScope] = useState<Scope>('open');
  const { data, error, loading, reload, setData } = useFetch<ServiceRequest[]>(`/api/requests?scope=${scope}`);
  const pull = usePullRefresh(reload);
  const toast = useToast();
  const [raising, setRaising] = useState(false);
  useNow(30_000);

  const keepOpen = useCallback((r: ServiceRequest) => r.status !== 'done', []);
  const { move, busy } = useCasMove<RequestStatus, ServiceRequest>({
    path: useCallback((id: number) => `/api/requests/${id}`, []),
    setData,
    reload,
    notify: toast.show,
    noun: 'Request',
    keep: scope === 'open' ? keepOpen : undefined,
  });

  useLive(['requests'], (e: LiveEvent) => {
    if (e.type === 'request.created' && canAct)
      Haptics.notificationAsync(Haptics.NotificationFeedbackType.Warning).catch(() => {});
    if (RELOAD_ON.has(e.type)) void reload();
  });

  const list = useMemo(() => sortRequests(data ?? []), [data]);

  const onMove = (req: ServiceRequest, to: RequestStatus) => {
    // Whoever starts (or directly finishes) an unassigned task takes it.
    const claim = staff && (to === 'in_progress' || !req.assignedTo);
    void move(
      req,
      to,
      claim
        ? { body: { assignedTo: staff.id }, optimistic: { assignedTo: staff.id, assignedName: staff.name } }
        : {},
    );
  };

  const onRaised = (r: ServiceRequest) => {
    setRaising(false);
    toast.show('Request raised');
    setData((l) => (l?.some((x) => x.id === r.id) ? l : [...(l ?? []), r]));
  };

  return (
    <View style={{ flex: 1 }}>
      <Screen refreshing={pull.refreshing} onRefresh={pull.onRefresh}>
        <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
          <Chips options={SCOPES} value={scope} onChange={setScope} format={(s) => SCOPE_LABEL[s]} />
          {canRaise && <Button small title="+ Raise request" onPress={() => setRaising(true)} />}
        </Row>
        <ErrorText error={error} />
        {!data && loading ? (
          <Loading />
        ) : list.length === 0 ? (
          <Empty text={scope === 'open' ? 'All caught up — no open requests.' : 'No requests today.'} />
        ) : (
          <View style={styles.grid}>
            {list.map((r) => (
              <View key={r.id} style={wide ? styles.cellWide : styles.cell}>
                <RequestCard req={r} busy={busy.has(r.id)} onMove={canAct ? (to) => onMove(r, to) : null} />
              </View>
            ))}
          </View>
        )}
      </Screen>
      <Sheet visible={raising} title="Raise request" onClose={() => setRaising(false)}>
        {raising && <RaiseRequestForm onSaved={onRaised} />}
      </Sheet>
      <Toast text={toast.text} onPress={toast.hide} />
    </View>
  );
}

const styles = StyleSheet.create({
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 12 },
  cell: { width: '100%' },
  cellWide: { flexBasis: 320, flexGrow: 1, maxWidth: 560 },
});
