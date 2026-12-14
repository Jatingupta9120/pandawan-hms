// Folio & check-out for one stay (opened from the room screen).
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';

import { confirmAsync } from '@/components/billing/confirm';
import { FolioLines, TotalsCard } from '@/components/billing/folio-view';
import { ChargeForm, CheckoutForm, DiscountForm } from '@/components/billing/stay-forms';
import { Badge, Body, Button, C, Card, Empty, ErrorText, KV, Loading, Row, Screen, Title } from '@/components/ui';
import { api, ApiError, qs } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { addDays, formatTime, isoDate, nights } from '@/lib/dates';
import { useLive } from '@/lib/live';
import { formatINR } from '@/lib/money';
import type { Folio, FolioLine, InvoiceSummary, Stay } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

type Panel = 'none' | 'charge' | 'discount' | 'checkout';

export default function StayScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { can } = useAuth();
  const isOwner = can();
  const stay = useFetch<Stay>(`/api/stays/${id}`);
  const folio = useFetch<Folio>(`/api/stays/${id}/folio`);
  const [panel, setPanel] = useState<Panel>('none');
  const [deleteError, setDeleteError] = useState<string | null>(null);

  // Delivered room-service orders post to the folio: keep it fresh.
  useLive(['orders'], () => void folio.reload());

  const reload = () => {
    void stay.reload();
    void folio.reload();
  };

  const s = stay.data;
  const active = s?.status === 'active';

  const deleteLine = async (line: FolioLine) => {
    const ok = await confirmAsync(
      'Delete line?',
      `${line.description} (${formatINR(line.amountPaise)}) will be removed. This is recorded in the audit log.`,
      'Delete',
    );
    if (!ok) return;
    setDeleteError(null);
    try {
      await api.del(`/api/folio-lines/${line.id}`);
      void folio.reload();
    } catch (e) {
      setDeleteError(e instanceof ApiError ? e.message : String(e));
    }
  };

  if (!s) {
    return (
      <Screen onRefresh={reload} refreshing={stay.loading}>
        {stay.error ? <ErrorText error={stay.error} /> : <Loading />}
      </Screen>
    );
  }

  return (
    <Screen onRefresh={reload} refreshing={stay.loading || folio.loading}>
      <Card>
        <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
          <Title>{s.guestName}</Title>
          <Badge text={active ? 'In house' : 'Checked out'} color={active ? C.info : C.muted} />
        </Row>
        <KV k="Room" v={s.roomNumber} />
        <KV k="Checked in" v={formatTime(s.checkedInAt)} />
        {s.checkedOutAt ? <KV k="Checked out" v={formatTime(s.checkedOutAt)} /> : null}
        <KV k="Tariff (locked)" v={`${formatINR(s.tariffPaise)} / night`} />
        <KV k="Adults" v={String(s.adults)} />
      </Card>

      {folio.error ? <ErrorText error={folio.error} /> : null}
      {!folio.data && !folio.error ? <Loading /> : null}
      {folio.data ? (
        <>
          {active && !folio.data.lines.some((l) => l.kind === 'room') ? <RoomEstimate stay={s} /> : null}
          <FolioLines lines={folio.data.lines} onDelete={active && isOwner ? (l) => void deleteLine(l) : undefined} />
          <ErrorText error={deleteError} />
          <TotalsCard totals={folio.data.totals} />
        </>
      ) : null}

      {active ? (
        <ActivePanel
          stay={s}
          panel={panel}
          setPanel={setPanel}
          onLineAdded={() => {
            setPanel('none');
            void folio.reload();
          }}
        />
      ) : (
        <ClosedInvoiceLink stay={s} />
      )}
    </Screen>
  );
}

/** Room nights are only posted at check-out; show what they will roughly be. */
function RoomEstimate({ stay }: { stay: Stay }) {
  const n = Math.max(1, nights(isoDate(new Date(stay.checkedInAt)), isoDate()));
  return (
    <Card style={{ backgroundColor: '#EFF8FF', borderColor: '#B2DDFF' }}>
      <Body bold>
        Estimated room charges: {n} night{n === 1 ? '' : 's'} × {formatINR(stay.tariffPaise)} = {formatINR(n * stay.tariffPaise)}
      </Body>
      <Body muted>Room nights (plus GST) are posted at check-out and are not in the totals below yet.</Body>
    </Card>
  );
}

function ActivePanel({
  stay,
  panel,
  setPanel,
  onLineAdded,
}: {
  stay: Stay;
  panel: Panel;
  setPanel: (p: Panel) => void;
  onLineAdded: () => void;
}) {
  const close = () => setPanel('none');
  if (panel === 'charge') return <ChargeForm stayId={stay.id} onDone={onLineAdded} onCancel={close} />;
  if (panel === 'discount') return <DiscountForm stayId={stay.id} onDone={onLineAdded} onCancel={close} />;
  if (panel === 'checkout')
    return (
      <CheckoutForm
        stayId={stay.id}
        guestName={stay.guestName}
        onCancel={close}
        onDone={(inv) => router.replace(`/invoice/${inv.id}`)}
      />
    );
  return (
    <Row style={{ flexWrap: 'wrap' }}>
      <Button title="+ Charge" variant="secondary" onPress={() => setPanel('charge')} />
      <Button title="Discount" variant="secondary" onPress={() => setPanel('discount')} />
      <Button title="Check out" onPress={() => setPanel('checkout')} />
    </Row>
  );
}

/** A closed stay's invoice: look it up in the invoices of its check-out day. */
function ClosedInvoiceLink({ stay }: { stay: Stay }) {
  const day = isoDate(stay.checkedOutAt ? new Date(stay.checkedOutAt) : new Date());
  const list = useFetch<InvoiceSummary[]>(`/api/invoices${qs({ from: addDays(day, -1), to: addDays(day, 1) })}`);
  const inv = list.data?.find((i) => i.stayId === stay.id);
  if (list.error) return <ErrorText error={list.error} />;
  if (!list.data) return <Loading />;
  if (!inv) return <Empty text="Stay is closed. Invoice not found — check the Billing tab." />;
  return <Button title={`View invoice ${inv.number}`} onPress={() => router.push(`/invoice/${inv.id}`)} />;
}
