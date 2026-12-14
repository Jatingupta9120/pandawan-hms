// Owner dashboard: today's numbers, audit log, tariffs, QR codes.
import { useState } from 'react';

import { Segmented } from '@/components/billing/segmented';
import { AuditLog } from '@/components/owner/audit-log';
import { QrCodes } from '@/components/owner/qr-codes';
import { Tariffs } from '@/components/owner/tariffs';
import { TodayTiles } from '@/components/owner/today-tiles';
import { Body, Empty, ErrorText, H2, Loading, Row, Screen } from '@/components/ui';
import { useAuth } from '@/lib/auth';
import { useLive } from '@/lib/live';
import type { TodayReport } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

const SECTIONS = ['Audit log', 'Tariffs', 'QR codes'] as const;
type Section = (typeof SECTIONS)[number];

export default function OwnerScreen() {
  const { can } = useAuth();
  if (!can()) return <Empty text="Owner only." />;
  return <OwnerDashboard />;
}

function OwnerDashboard() {
  const report = useFetch<TodayReport>('/api/reports/today');
  const [section, setSection] = useState<Section>('Audit log');
  const [tick, setTick] = useState(0);

  useLive(['rooms', 'orders', 'requests'], () => void report.reload());

  const refresh = () => {
    void report.reload();
    setTick((t) => t + 1);
  };

  return (
    <Screen onRefresh={refresh} refreshing={report.loading && !!report.data}>
      <Row style={{ justifyContent: 'space-between' }}>
        <H2>Today</H2>
        {report.data ? <Body muted>{report.data.date}</Body> : null}
      </Row>
      <ErrorText error={report.error} />
      {report.data ? <TodayTiles report={report.data} /> : report.error ? null : <Loading />}
      <Segmented options={SECTIONS} value={section} onChange={setSection} />
      {section === 'Audit log' ? <AuditLog refreshTick={tick} /> : null}
      {section === 'Tariffs' ? <Tariffs refreshTick={tick} /> : null}
      {section === 'QR codes' ? <QrCodes refreshTick={tick} /> : null}
    </Screen>
  );
}
