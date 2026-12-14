// Billing tab › Invoices: date-range filtered invoice list with total.
import { router } from 'expo-router';
import { useState } from 'react';
import { Text } from 'react-native';

import { Body, C, Card, Chips, Empty, ErrorText, KV, Loading, Row } from '@/components/ui';
import { qs } from '@/lib/api';
import { addDays, formatTime, isoDate } from '@/lib/dates';
import { formatINR } from '@/lib/money';
import type { InvoiceSummary } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

import { formatMode } from './format';
import { useRefreshTick } from './use-refresh';

const RANGES = { today: 0, '7d': 6, '30d': 29 } as const;
type Range = keyof typeof RANGES;
const RANGE_LABELS: Record<Range, string> = { today: 'Today', '7d': '7 days', '30d': '30 days' };

export function useInvoices(range: Range) {
  const to = isoDate();
  return useFetch<InvoiceSummary[]>(`/api/invoices${qs({ from: addDays(to, -RANGES[range]), to })}`);
}

export function InvoicesSection({ refreshTick }: { refreshTick: number }) {
  const [range, setRange] = useState<Range>('today');
  const list = useInvoices(range);
  useRefreshTick(refreshTick, list.reload);
  const rows = list.data ?? [];
  const total = rows.reduce((sum, i) => sum + i.totalPaise, 0);

  return (
    <>
      <Chips options={Object.keys(RANGES) as Range[]} value={range} onChange={setRange} format={(r) => RANGE_LABELS[r]} />
      <Card>
        <KV k={`${RANGE_LABELS[range]} · ${rows.length} invoice${rows.length === 1 ? '' : 's'}`} v={formatINR(total)} strong />
      </Card>
      <ErrorText error={list.error} />
      {!list.data && !list.error ? <Loading /> : null}
      {list.data && rows.length === 0 ? <Empty text="No invoices in this period." /> : null}
      {rows.map((i) => (
        <Card key={i.id} onPress={() => router.push(`/invoice/${i.id}`)}>
          <Row style={{ justifyContent: 'space-between' }}>
            <Body bold>{i.number}</Body>
            <Text style={{ fontSize: 17, fontWeight: '700', color: C.text }}>{formatINR(i.totalPaise)}</Text>
          </Row>
          <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
            <Body>{i.billToName}</Body>
            <Body muted>
              {formatMode(i.paymentMode)} · {formatTime(i.createdAt)}
            </Body>
          </Row>
        </Card>
      ))}
    </>
  );
}
