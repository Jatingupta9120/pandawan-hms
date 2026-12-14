// Owner › Room tariffs: inline edit, audited server-side.
import { useState } from 'react';

import { useRefreshTick } from '@/components/billing/use-refresh';
import { Body, Button, Card, Empty, ErrorText, Field, H2, Loading, Row } from '@/components/ui';
import { api } from '@/lib/api';
import { formatINR, rupeesToPaise } from '@/lib/money';
import type { Room, RoomBoardItem } from '@/lib/types';
import { useAction, useFetch } from '@/lib/use-fetch';

const paiseToRupeesText = (p: number) => (p % 100 === 0 ? String(p / 100) : (p / 100).toFixed(2));

export function Tariffs({ refreshTick }: { refreshTick: number }) {
  const list = useFetch<RoomBoardItem[]>('/api/rooms');
  useRefreshTick(refreshTick, list.reload);
  const rows = [...(list.data ?? [])].sort((a, b) => a.number.localeCompare(b.number, undefined, { numeric: true }));
  return (
    <>
      <Body muted>Tariff changes apply to new check-ins (in-house stays keep their locked rate) and are recorded in the audit log.</Body>
      <ErrorText error={list.error} />
      {!list.data && !list.error ? <Loading /> : null}
      {list.data && rows.length === 0 ? <Empty text="No rooms." /> : null}
      {rows.map((r) => (
        <TariffRow key={`${r.id}:${r.tariffPaise}`} room={r} onSaved={() => void list.reload()} />
      ))}
    </>
  );
}

function TariffRow({ room, onSaved }: { room: Room; onSaved: () => void }) {
  const [text, setText] = useState(paiseToRupeesText(room.tariffPaise));
  const paise = rupeesToPaise(text);
  const changed = Number.isFinite(paise) && paise !== room.tariffPaise;
  const save = useAction(async () => {
    if (!Number.isFinite(paise) || paise <= 0) throw new Error('Enter a tariff in rupees');
    await api.patch<Room>(`/api/rooms/${room.id}`, { tariffPaise: paise });
    onSaved();
  });
  return (
    <Card>
      <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
        <H2>
          Room {room.number} · {room.type}
        </H2>
        <Body muted>Now {formatINR(room.tariffPaise)}</Body>
      </Row>
      <Field label="Tariff per night (₹)" value={text} onChangeText={setText} keyboardType="decimal-pad" />
      <ErrorText error={save.error} />
      <Button title="Save tariff" small onPress={() => void save.run()} busy={save.busy} disabled={!changed} />
    </Card>
  );
}
