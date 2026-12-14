import { useMemo, useRef, useState } from 'react';

import { RAISABLE_TYPES, requestTitle } from '@/components/tasks/request-meta';
import { Body, Button, Chips, ErrorText, Field, Loading } from '@/components/ui';
import { api, newKey } from '@/lib/api';
import type { RequestType, RoomBoardItem, ServiceRequest } from '@/lib/types';
import { useAction, useFetch } from '@/lib/use-fetch';

/** Front desk / owner: raise a service request for a room (idempotent POST). */
export function RaiseRequestForm({ onSaved }: { onSaved: (r: ServiceRequest) => void }) {
  const rooms = useFetch<RoomBoardItem[]>('/api/rooms');
  const [roomNumber, setRoomNumber] = useState<string | undefined>(undefined);
  const [type, setType] = useState<(typeof RAISABLE_TYPES)[number]>('housekeeping');
  const [note, setNote] = useState('');
  const [invalid, setInvalid] = useState<string | null>(null);
  const key = useRef(newKey());

  const numbers = useMemo(
    () =>
      (rooms.data ?? [])
        .map((r) => r.number)
        .sort((a, b) => a.localeCompare(b, undefined, { numeric: true })),
    [rooms.data],
  );

  const save = useAction(async (body: { roomId: number; type: RequestType; note: string }) => {
    const created = await api.post<ServiceRequest>('/api/requests', body, { idempotencyKey: key.current });
    key.current = newKey();
    return created;
  });

  const submit = async () => {
    const room = rooms.data?.find((r) => r.number === roomNumber);
    if (!room) return setInvalid('Pick a room.');
    setInvalid(null);
    const created = await save.run({ roomId: room.id, type, note: note.trim() });
    if (created) onSaved(created);
  };

  return (
    <>
      <Body bold>Room</Body>
      <ErrorText error={rooms.error} />
      {!rooms.data && rooms.loading ? (
        <Loading />
      ) : (
        <Chips
          options={numbers}
          value={roomNumber}
          onChange={(n) => {
            setRoomNumber(n);
            key.current = newKey(); // different request → different key
          }}
          format={(n) => n}
        />
      )}
      <Body bold>Type</Body>
      <Chips
        options={RAISABLE_TYPES}
        value={type}
        onChange={(t) => {
          setType(t);
          key.current = newKey();
        }}
        format={requestTitle}
      />
      <Field label="Note (optional)" value={note} onChangeText={setNote} placeholder="e.g. 2 extra towels" multiline />
      <ErrorText error={invalid ?? save.error} />
      <Button title="Raise request" onPress={() => void submit()} busy={save.busy} />
    </>
  );
}
