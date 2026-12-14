// Owner › Audit log.
import { useState } from 'react';
import { Text } from 'react-native';

import { useRefreshTick } from '@/components/billing/use-refresh';
import { Body, C, Card, Chips, Empty, ErrorText, Loading, Row } from '@/components/ui';
import { formatTime } from '@/lib/dates';
import type { AuditEntry } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

import { actionLabel, AUDIT_FILTERS, matchesFilter, summarizeDetail, type AuditFilter } from './audit-summary';

export function AuditLog({ refreshTick }: { refreshTick: number }) {
  const list = useFetch<AuditEntry[]>('/api/audit');
  useRefreshTick(refreshTick, list.reload);
  const [filter, setFilter] = useState<AuditFilter>('all');
  const rows = (list.data ?? []).filter((e) => matchesFilter(e.action, filter));
  return (
    <>
      <Chips options={AUDIT_FILTERS} value={filter} onChange={setFilter} />
      <ErrorText error={list.error} />
      {!list.data && !list.error ? <Loading /> : null}
      {list.data && rows.length === 0 ? <Empty text="No audit entries." /> : null}
      {rows.map((e) => {
        const summary = summarizeDetail(e.detail);
        return (
          <Card key={e.id}>
            <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
              <Body bold>{actionLabel(e.action)}</Body>
              <Body muted>{formatTime(e.createdAt)}</Body>
            </Row>
            <Body muted>
              {e.staffName || 'System'} · {e.entity} #{e.entityId}
            </Body>
            {summary ? <Text style={{ color: C.text, fontSize: 14 }}>{summary}</Text> : null}
          </Card>
        );
      })}
    </>
  );
}
