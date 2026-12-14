// Billing tab › Banquets: list, generate invoice for booked events.
import { router } from 'expo-router';
import { useState } from 'react';

import { Badge, Body, Button, Card, Chips, Empty, ErrorText, H2, Loading, Row, label } from '@/components/ui';
import { api } from '@/lib/api';
import { formatINR, formatRate } from '@/lib/money';
import { PAYMENT_MODES, type Banquet, type Invoice, type PaymentMode } from '@/lib/types';
import { useAction, useFetch } from '@/lib/use-fetch';

import { BANQUET_GST_BP, banquetSubtotal } from './banquet-math';
import { BANQUET_COLORS } from './colors';
import { formatMode } from './format';
import { useRefreshTick } from './use-refresh';

export function BanquetsSection({ refreshTick }: { refreshTick: number }) {
  const list = useFetch<Banquet[]>('/api/banquets');
  useRefreshTick(refreshTick, list.reload);
  const rows = [...(list.data ?? [])].sort((a, b) => b.eventDate.localeCompare(a.eventDate));
  return (
    <>
      <Button title="+ New banquet" onPress={() => router.push('/banquet/new')} />
      <ErrorText error={list.error} />
      {!list.data && !list.error ? <Loading /> : null}
      {list.data && rows.length === 0 ? <Empty text="No banquets yet." /> : null}
      {rows.map((b) => (
        <BanquetCard key={b.id} b={b} onBilled={() => void list.reload()} />
      ))}
    </>
  );
}

function BanquetCard({ b, onBilled }: { b: Banquet; onBilled: () => void }) {
  const [picking, setPicking] = useState(false);
  const [mode, setMode] = useState<PaymentMode | undefined>();
  // Natural key: one invoice per banquet, so a retry returns the same invoice.
  const gen = useAction(async () => {
    if (!mode) throw new Error('Choose a payment mode');
    const inv = await api.post<Invoice>(`/api/banquets/${b.id}/invoice`, { paymentMode: mode });
    onBilled();
    router.push(`/invoice/${inv.id}`);
  });
  return (
    <Card>
      <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
        <H2>{b.customerName}</H2>
        <Badge text={label(b.status)} color={BANQUET_COLORS[b.status]} />
      </Row>
      <Body muted>
        {b.eventDate} · {b.plates} plates · {b.customerPhone}
      </Body>
      <Body>
        Est. {formatINR(banquetSubtotal(b))} + GST {formatRate(BANQUET_GST_BP)}
      </Body>
      {b.status === 'billed' && b.invoiceId ? (
        <Button title="View invoice" variant="secondary" small onPress={() => router.push(`/invoice/${b.invoiceId}`)} />
      ) : null}
      {b.status === 'booked' && !picking ? (
        <Button title="Generate invoice" small onPress={() => setPicking(true)} />
      ) : null}
      {b.status === 'booked' && picking ? (
        <>
          <Body muted>Payment mode</Body>
          <Chips options={PAYMENT_MODES} value={mode} onChange={setMode} format={formatMode} />
          <ErrorText error={gen.error} />
          <Row>
            <Button title="Create invoice" onPress={() => void gen.run()} busy={gen.busy} disabled={!mode} />
            <Button title="Cancel" variant="secondary" onPress={() => setPicking(false)} disabled={gen.busy} />
          </Row>
        </>
      ) : null}
    </Card>
  );
}
