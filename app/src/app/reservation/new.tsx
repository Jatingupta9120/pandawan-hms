// New reservation (phone / walk-in / OTA): guest, room type, optional room, dates, adults, source, note.
import { router } from 'expo-router';
import { useRef, useState } from 'react';
import { View } from 'react-native';

import { GuestPicker } from '@/components/frontdesk/GuestPicker';
import { errorMessage, ROOMS_PATH, roomTypes, today } from '@/components/frontdesk/shared';
import { StayDates, validateDates } from '@/components/frontdesk/StayDates';
import { Stepper } from '@/components/frontdesk/Stepper';
import { Body, Button, Card, Chips, ErrorText, Field, H2, KV, label, Loading, Screen } from '@/components/ui';
import { api, newKey } from '@/lib/api';
import { addDays, nights } from '@/lib/dates';
import { formatINR } from '@/lib/money';
import type { Guest, NewReservation, Reservation, ReservationSource, RoomBoardItem } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

/** Staff-entered sources; direct_web comes only from the booking widget. */
const STAFF_SOURCES = ['phone', 'walkin', 'ota'] as const satisfies readonly ReservationSource[];
const ANY_ROOM = 'any';

export default function NewReservationScreen() {
  const day = today();
  const rooms = useFetch<RoomBoardItem[]>(ROOMS_PATH);
  const [guest, setGuest] = useState<Guest | null>(null);
  const [type, setType] = useState<string | undefined>();
  const [roomChoice, setRoomChoice] = useState<string>(ANY_ROOM);
  const [dates, setDates] = useState({ checkIn: day, checkOut: addDays(day, 1) });
  const [adults, setAdults] = useState(2);
  const [source, setSource] = useState<(typeof STAFF_SOURCES)[number]>('phone');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const key = useRef(newKey());

  if (!rooms.data) return <Screen>{rooms.loading ? <Loading /> : <ErrorText error={rooms.error ?? 'Could not load rooms'} />}</Screen>;

  const types = roomTypes(rooms.data);
  const roomType = type ?? types[0];
  const ofType = rooms.data.filter((r) => r.type === roomType && r.status !== 'maintenance');
  const tariff = rooms.data.find((r) => r.type === roomType)?.tariffPaise ?? 0;
  const datesError = validateDates(dates.checkIn, dates.checkOut);
  const n = datesError ? 0 : nights(dates.checkIn, dates.checkOut);

  const save = async () => {
    if (!guest) return setError('Pick or add the guest first');
    if (!roomType) return setError('Pick a room type');
    if (datesError) return setError(datesError);
    if (dates.checkIn < day) return setError('Check-in cannot be in the past');
    setBusy(true);
    setError(null);
    try {
      const body: NewReservation = {
        guestId: guest.id,
        roomType,
        roomId: roomChoice === ANY_ROOM ? undefined : Number(roomChoice),
        checkInDate: dates.checkIn,
        checkOutDate: dates.checkOut,
        adults,
        source,
        note: note.trim() || undefined,
      };
      await api.post<Reservation>('/api/reservations', body, { idempotencyKey: key.current });
      key.current = newKey();
      router.back();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Screen>
      <H2>1. Guest</H2>
      <GuestPicker value={guest} onChange={setGuest} />

      <H2>2. Room</H2>
      <Card>
        <Chips
          options={types}
          value={roomType}
          onChange={(t) => {
            setType(t);
            setRoomChoice(ANY_ROOM);
          }}
        />
        <Body muted>Specific room (optional)</Body>
        <Chips
          options={[ANY_ROOM, ...ofType.map((r) => String(r.id))]}
          value={roomChoice}
          onChange={setRoomChoice}
          format={(v) => (v === ANY_ROOM ? 'Any' : `Room ${ofType.find((r) => String(r.id) === v)?.number ?? v}`)}
        />
      </Card>

      <H2>3. Dates & guests</H2>
      <Card>
        <StayDates checkIn={dates.checkIn} checkOut={dates.checkOut} onChange={setDates} />
        <Stepper label="Adults" value={adults} onChange={setAdults} />
      </Card>

      <H2>4. Source & note</H2>
      <Card>
        <Chips options={STAFF_SOURCES} value={source} onChange={setSource} format={(s) => (s === 'ota' ? 'OTA' : label(s))} />
        <Field label="Note" value={note} onChangeText={setNote} placeholder="Early arrival, extra bed, OTA ref…" multiline />
      </Card>

      {n > 0 && tariff > 0 && (
        <Card>
          <KV k={`${n} night${n > 1 ? 's' : ''} × ${formatINR(tariff)}`} v={formatINR(tariff * n)} strong />
          <Body muted>Estimate before GST.</Body>
        </Card>
      )}

      <ErrorText error={error} />
      <View>
        <Button title="Save reservation" onPress={() => void save()} busy={busy} disabled={!guest || !!datesError} />
      </View>
    </Screen>
  );
}
