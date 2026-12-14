// Billing tab: invoices by date range and banquet billing.
import { useState } from 'react';

import { BanquetsSection } from '@/components/billing/banquets-section';
import { InvoicesSection } from '@/components/billing/invoices-section';
import { Segmented } from '@/components/billing/segmented';
import { Screen } from '@/components/ui';

const SECTIONS = ['Invoices', 'Banquets'] as const;
type Section = (typeof SECTIONS)[number];

export default function BillingScreen() {
  const [section, setSection] = useState<Section>('Invoices');
  const [tick, setTick] = useState(0);
  return (
    <Screen onRefresh={() => setTick((t) => t + 1)}>
      <Segmented options={SECTIONS} value={section} onChange={setSection} />
      {section === 'Invoices' ? <InvoicesSection refreshTick={tick} /> : <BanquetsSection refreshTick={tick} />}
    </Screen>
  );
}
