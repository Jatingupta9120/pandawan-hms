// Room detail: status, tariff, guest in house, and the actions that fit the status.
import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';

import { errorMessage, patchRoomStatus, ROOM_MANUAL_MOVES, ROOMS_PATH } from '@/components/frontdesk/shared';
import { Badge, Body, Button, Card, Empty, ErrorText, Field, H2, KV, label, Loading, Row, ROOM_COLORS, Screen, Title } from '@/components/ui';
import { api, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { formatTime } from '@/lib/dates';
import { useLive } from '@/lib/live';
import { formatINR, rupeesToPaise } from '@/lib/money';
import type { Room, RoomBoardItem, RoomStatus } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

export default function RoomScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const roomId = Number(id);
  const { data, error, loading, reload } = useFetch<RoomBoardItem[]>(ROOMS_PATH);
  const { can } = useAuth();
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  useLive(['rooms', 'requests'], () => void reload());

  const room = data?.find((r) => r.id === roomId);

  const move = async (to: RoomStatus) => {
    if (!room) return;
    setBusy(true);
    setMsg(null);
    try {
      await patchRoomStatus(room, to);
    } catch (e) {
      setMsg(e instanceof ApiError && e.isConflict ? 'Room changed — refreshed' : errorMessage(e));
    } finally {
      await reload();
      setBusy(false);
    }
  };

  if (!data) return <Screen>{loading ? <Loading /> : <ErrorText error={error ?? 'Could not load room'} />}</Screen>;
  if (!room) return <Screen><Empty text="Room not found" /></Screen>;

  const checkIn = () =>
    router.push({
      pathname: '/checkin',
      params: room.arrival ? { roomId: String(room.id), reservationId: String(room.arrival.reservationId) } : { roomId: String(room.id) },
    });

  return (
    <Screen refreshing={loading} onRefresh={() => void reload()}>
      <Stack.Screen options={{ title: `Room ${room.number}` }} />
      <Card>
        <Row style={{ justifyContent: 'space-between' }}>
          <Title>Room {room.number}</Title>
          <Badge text={label(room.status)} color={ROOM_COLORS[room.status]} />
        </Row>
        <KV k="Type" v={room.type} />
        <KV k="Tariff / night" v={formatINR(room.tariffPaise)} />
        {room.dnd && <KV k="Do not disturb" v="On" />}
        {room.openRequests > 0 && <KV k="Open requests" v={String(room.openRequests)} />}
      </Card>
      <ErrorText error={msg ?? error} />

      {room.status === 'vacant' && (
        <View style={{ gap: 8 }}>
          {room.arrival && (
            <Card>
              <Body muted>Arriving today</Body>
              <H2>{room.arrival.guestName}</H2>
            </Card>
          )}
          <Button title={room.arrival ? `Check in ${room.arrival.guestName}` : 'Check in walk-in guest'} onPress={checkIn} disabled={busy} />
        </View>
      )}

      {room.status === 'occupied' && room.stay && (
        <View style={{ gap: 8 }}>
          <Card onPress={() => router.push(`/guest/${room.stay!.guestId}`)}>
            <Body muted>Guest in house</Body>
            <H2>{room.stay.guestName} ›</H2>
            <Body muted>{room.stay.guestPhone}</Body>
            <KV k="Checked in" v={formatTime(room.stay.checkedInAt)} />
            <KV k="Adults" v={String(room.stay.adults)} />
          </Card>
          <Button title="Open folio & check-out" onPress={() => router.push(`/stay/${room.stay!.id}`)} />
        </View>
      )}

      {(ROOM_MANUAL_MOVES[room.status] ?? []).map((m) => (
        <Button key={m.to} title={m.title} variant={m.to === 'vacant' ? 'primary' : 'secondary'} onPress={() => void move(m.to)} busy={busy} />
      ))}

      {can('owner') && <TariffEditor room={room} onSaved={() => void reload()} />}
    </Screen>
  );
}

function TariffEditor({ room, onSaved }: { room: Room; onSaved: () => void }) {
  const [value, setValue] = useState(String(room.tariffPaise / 100));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = async () => {
    const paise = rupeesToPaise(value);
    if (!Number.isFinite(paise) || paise <= 0) return setError('Enter the tariff in rupees, e.g. 3500');
    setBusy(true);
    setError(null);
    try {
      await api.patch<Room>(`${ROOMS_PATH}/${room.id}`, { tariffPaise: paise });
      onSaved();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card>
      <H2>Tariff (owner)</H2>
      <Field label="Rate per night (₹, before GST)" value={value} onChangeText={setValue} keyboardType="decimal-pad" />
      <ErrorText error={error} />
      <Body muted>Changes apply to new check-ins; they are recorded in the audit log.</Body>
      <Button title="Save tariff" onPress={() => void save()} busy={busy} />
    </Card>
  );
}
