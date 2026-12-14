// Bottom sheet with a reservation's details and the actions its status allows.
import { router } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, ScrollView, View } from 'react-native';

import { Badge, Body, Button, C, Chips, ErrorText, H2, KV, label, Row } from '@/components/ui';
import { ApiError } from '@/lib/api';
import { formatDateRange, nights } from '@/lib/dates';
import type { Reservation, RoomBoardItem } from '@/lib/types';

import { errorMessage, freeRoomsFor, patchReservation, RES_COLORS, today } from './shared';

type Props = {
  reservation: Reservation | null;
  rooms: readonly RoomBoardItem[];
  all: readonly Reservation[];
  onClose: () => void;
  onChanged: () => void;
  /** Open straight on the cancel confirmation. */
  startCancel?: boolean;
};

export function ReservationSheet({ reservation, ...rest }: Props) {
  return (
    <Modal visible={!!reservation} transparent animationType="slide" onRequestClose={rest.onClose}>
      <Pressable style={{ flex: 1, backgroundColor: 'rgba(0,0,0,0.35)' }} onPress={rest.onClose} accessibilityLabel="Close" />
      <View style={{ maxHeight: '85%', backgroundColor: C.bg, borderTopLeftRadius: 16, borderTopRightRadius: 16 }}>
        <ScrollView contentContainerStyle={{ padding: 16, gap: 12 }} keyboardShouldPersistTaps="handled">
          {reservation && (
            <ReservationDetails key={reservation.id} res={reservation} {...rest} />
          )}
        </ScrollView>
      </View>
    </Modal>
  );
}

function ReservationDetails({ res, rooms, all, onClose, onChanged, startCancel }: Omit<Props, 'reservation'> & { res: Reservation }) {
  const free = freeRoomsFor(res, rooms, all);
  const [roomId, setRoomId] = useState<number | undefined>(res.roomId ?? free[0]?.id);
  const [confirmCancel, setConfirmCancel] = useState(!!startCancel);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const go = (path: Parameters<typeof router.push>[0]) => {
    onClose();
    router.push(path);
  };

  const patch = async (body: Parameters<typeof patchReservation>[1]) => {
    setBusy(true);
    setError(null);
    try {
      await patchReservation(res, body);
      onChanged();
      onClose();
    } catch (e) {
      setError(e instanceof ApiError && e.isConflict ? `${e.message} — booking changed, refreshed` : errorMessage(e));
      if (e instanceof ApiError && e.isConflict) onChanged();
    } finally {
      setBusy(false);
    }
  };

  const open = res.status === 'pending' || res.status === 'booked';
  const needsRoom = res.status === 'pending' || (res.status === 'booked' && !res.roomId);
  const roomOptions = free.map((r) => String(r.id));
  const n = nights(res.checkInDate, res.checkOutDate);

  return (
    <View style={{ gap: 10 }}>
      <Row style={{ justifyContent: 'space-between' }}>
        <H2>
          #{res.id} · {res.guestName}
        </H2>
        <Badge text={label(res.status)} color={RES_COLORS[res.status]} />
      </Row>
      <Pressable onPress={() => go(`/guest/${res.guestId}`)}>
        <Body muted>{res.guestPhone} · view guest ›</Body>
      </Pressable>
      <KV k="Dates" v={`${formatDateRange(res.checkInDate, res.checkOutDate)} (${n} night${n > 1 ? 's' : ''})`} />
      <KV k="Room" v={res.roomNumber ? `${res.roomNumber} (${res.roomType})` : `${res.roomType} — not assigned`} />
      <KV k="Adults" v={String(res.adults)} />
      <KV k="Source" v={res.source === 'ota' ? 'OTA' : label(res.source)} />
      {res.note ? <Body muted>Note: {res.note}</Body> : null}

      {needsRoom && (
        <View style={{ gap: 6 }}>
          <Body bold>{res.status === 'pending' ? 'Assign a room to confirm' : 'Assign a room'}</Body>
          {free.length === 0 ? (
            <Body muted>No free {res.roomType} room for these dates.</Body>
          ) : (
            <Chips
              options={roomOptions}
              value={roomId ? String(roomId) : undefined}
              onChange={(v) => setRoomId(Number(v))}
              format={(v) => `Room ${rooms.find((r) => String(r.id) === v)?.number ?? v}`}
            />
          )}
          <Button
            title={res.status === 'pending' ? 'Confirm booking' : 'Assign room'}
            onPress={() => void patch(res.status === 'pending' ? { to: 'booked', roomId } : { roomId })}
            disabled={!roomId}
            busy={busy}
          />
        </View>
      )}

      {res.status === 'booked' && res.roomId && res.checkInDate <= today() && (
        <Button
          title="Check in now"
          onPress={() => go({ pathname: '/checkin', params: { roomId: String(res.roomId), reservationId: String(res.id) } })}
          disabled={busy}
        />
      )}
      {res.status === 'checked_in' && res.roomId && <Button title="Open room" onPress={() => go(`/room/${res.roomId}`)} />}

      <ErrorText error={error} />
      {open &&
        (confirmCancel ? (
          <View style={{ gap: 8 }}>
            <Body bold>Cancel booking #{res.id} for {res.guestName}?</Body>
            <Row>
              <Button title="Yes, cancel" variant="danger" onPress={() => void patch({ to: 'cancelled' })} busy={busy} />
              <Button title="Keep it" variant="secondary" onPress={() => setConfirmCancel(false)} disabled={busy} />
            </Row>
          </View>
        ) : (
          <Button title="Cancel booking" variant="danger" onPress={() => setConfirmCancel(true)} disabled={busy} />
        ))}
      <Button title="Close" variant="secondary" onPress={onClose} disabled={busy} />
    </View>
  );
}
