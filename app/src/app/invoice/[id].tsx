// A frozen GST tax invoice: view, print, share as PDF.
import { useLocalSearchParams } from 'expo-router';

import { FolioLines, TotalsCard } from '@/components/billing/folio-view';
import { formatMode } from '@/components/billing/format';
import { printInvoice, shareInvoicePdf } from '@/components/billing/invoice-file';
import { Button, Card, ErrorText, KV, Loading, Row, Screen, Title } from '@/components/ui';
import { formatTime } from '@/lib/dates';
import type { Invoice } from '@/lib/types';
import { useAction, useFetch } from '@/lib/use-fetch';

export default function InvoiceScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const inv = useFetch<Invoice>(`/api/invoices/${id}`);
  const print = useAction(() => printInvoice(id));
  const share = useAction(() => shareInvoicePdf(id, inv.data?.number ?? id));

  const d = inv.data;
  if (!d) {
    return (
      <Screen onRefresh={() => void inv.reload()} refreshing={inv.loading}>
        {inv.error ? <ErrorText error={inv.error} /> : <Loading />}
      </Screen>
    );
  }

  return (
    <Screen onRefresh={() => void inv.reload()} refreshing={inv.loading}>
      <Card>
        <Title>Tax invoice {d.number}</Title>
        <KV k="Date" v={formatTime(d.createdAt)} />
        <KV k="Bill to" v={d.billToName} />
        {d.billToGstin ? <KV k="GSTIN" v={d.billToGstin} /> : null}
        <KV k="Payment" v={formatMode(d.paymentMode)} />
        <KV k="For" v={d.stayId ? `Stay #${d.stayId}` : d.banquetId ? `Banquet #${d.banquetId}` : '—'} />
      </Card>
      <Row style={{ flexWrap: 'wrap' }}>
        <Button title="Print" onPress={() => void print.run()} busy={print.busy} disabled={share.busy} />
        <Button title="Share PDF" variant="secondary" onPress={() => void share.run()} busy={share.busy} disabled={print.busy} />
      </Row>
      <ErrorText error={print.error ?? share.error} />
      <FolioLines lines={d.lines} />
      <TotalsCard
        totals={{
          subtotalPaise: d.subtotalPaise,
          cgstPaise: d.cgstPaise,
          sgstPaise: d.sgstPaise,
          totalPaise: d.totalPaise,
          slabs: d.slabs,
        }}
      />
    </Screen>
  );
}
