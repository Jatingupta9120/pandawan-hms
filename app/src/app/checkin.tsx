// One-screen check-in: A) who (search / new guest + ID scan), B) stay (reservation or walk-in), confirm.
import { router, useLocalSearchParams } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { View } from 'react-native';

import { GuestPicker } from '@/components/frontdesk/GuestPicker';
import { errorMessage, ROOMS_PATH, today } from '@/components/frontdesk/shared';
import { StayDates, validateDates } from '@/components/frontdesk/StayDates';
import { Stepper } from '@/components/frontdesk/Stepper';
import { Badge, Body, Button, C, Card, ErrorText, H2, KV, label, Loading, Row, ROOM_COLORS, Screen } from '@/components/ui';
import { api, ApiError, newKey, qs } from '@/lib/api';
import { addDays, nights } from '@/lib/dates';
import { formatINR } from '@/lib/money';
import type { Guest, GuestDetail, NewReservation, Reservation, RoomBoardItem, Stay } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

export default function CheckinScreen() {
  const params = useLocalSearchParams<{ roomId: string; reservationId?: string }>();
  const roomId = Number(params.roomId);
  const reservationId = params.reservationId ? Number(params.reservationId) : undefined;
  const day = today();

  const rooms = useFetch<RoomBoardItem[]>(ROOMS_PATH);
  const resList = useFetch<Reservation[]>(
    reservationId ? `/api/reservations${qs({ from: addDays(day, -30), to: addDays(day, 30) })}` : null,
  );
  const room = rooms.data?.find((r) => r.id === roomId);
  const reservation = reservationId ? resList.data?.find((r) => r.id === reservationId) : undefined;

  const [guest, setGuest] = useState<Guest | null>(null);
  const [dates, setDates] = useState({ checkIn: day, checkOut: addDays(day, 1) });
  const [adultsInput, setAdults] = useState<number | null>(null);
  const [walkin, setWalkin] = useState<Reservation | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const resKey = useRef(newKey());
  const stayKey = useRef(newKey());

  // Prefill guest and adults from the reservation being checked in.
  const resGuestId = reservation?.guestId;
  useEffect(() => {
    if (!resGuestId) return;
    let live = true;
    api
      .get<GuestDetail>(`/api/guests/${resGuestId}`)
      .then((g) => live && setGuest((cur) => cur ?? g))
      .catch(() => undefined); // staff can still search the guest manually
    return () => {
      live = false;
    };
  }, [resGuestId]);

  if (!rooms.data || (reservationId && !resList.data)) {
    return <Screen>{rooms.loading || resList.loading ? <Loading /> : <ErrorText error={rooms.error ?? resList.error ?? 'Loading…'} />}</Screen>;
  }
  if (!room) return <Screen><ErrorText error="Room not found" /></Screen>;
  if (reservationId && !reservation) return <Screen><ErrorText error={`Reservation #${reservationId} not found or not active`} /></Screen>;
  if (reservation && reservation.status !== 'booked' && reservation.status !== 'pending')
    return <Screen><ErrorText error={`Reservation #${reservation.id} is ${label(reservation.status).toLowerCase()}`} /></Screen>;

  const booking = reservation ?? walkin;
  const adults = adultsInput ?? reservation?.adults ?? 2;
  const checkOut = booking?.checkOutDate ?? dates.checkOut;
  const n = Math.max(1, nights(day, checkOut));
  const datesError = booking ? null : validateDates(day, dates.checkOut);

  const submit = async () => {
    if (!guest) return setError('Pick or add the guest first');
    if (datesError) return setError(datesError);
    setBusy(true);
    setError(null);
    try {
      let resId = booking?.id;
      if (!resId) {
        const body: NewReservation = {
          guestId: guest.id,
          roomType: room.type,
          roomId: room.id,
          checkInDate: day,
          checkOutDate: dates.checkOut,
          adults,
          source: 'walkin',
        };
        const created = await api.post<Reservation>('/api/reservations', body, { idempotencyKey: resKey.current });
        setWalkin(created);
        resId = created.id;
      }
      await api.post<Stay>('/api/stays', { roomId: room.id, guestId: guest.id, reservationId: resId, adults }, { idempotencyKey: stayKey.current });
      resKey.current = newKey();
      stayKey.current = newKey();
      router.replace(`/room/${room.id}`);
    } catch (e) {
      if (e instanceof ApiError && e.isConflict) {
        setError(`${e.message} — room status refreshed.`);
        void rooms.reload();
      } else setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Screen>
      <Card>
        <Row style={{ justifyContent: 'space-between' }}>
          <H2>
            Room {room.number} · {room.type}
          </H2>
          <Badge text={label(room.status)} color={ROOM_COLORS[room.status]} />
        </Row>
        <KV k="Tariff / night" v={formatINR(room.tariffPaise)} />
        {room.status !== 'vacant' && <Body>This room is not vacant, so check-in will be refused.</Body>}
      </Card>

      <H2>1. Guest</H2>
      <GuestPicker value={guest} onChange={setGuest} />

      <H2>2. Stay</H2>
      <Card>
        {booking ? (
          <View style={{ gap: 6 }}>
            <Body bold>{reservation ? `Reservation #${booking.id} · ${booking.guestName}` : `Walk-in booking #${booking.id} created`}</Body>
            <KV k="Check-in" v={booking.checkInDate} />
            <KV k="Check-out" v={booking.checkOutDate} />
            {walkin && <Body muted>Finishing check-in for this booking.</Body>}
          </View>
        ) : (
          <StayDates fixedCheckIn checkIn={day} checkOut={dates.checkOut} onChange={setDates} />
        )}
        <Stepper label="Adults" value={adults} onChange={setAdults} />
      </Card>

      <Card style={{ borderColor: C.primary }}>
        <KV k={`${n} night${n > 1 ? 's' : ''} × ${formatINR(room.tariffPaise)}`} v={formatINR(room.tariffPaise * n)} strong />
        <Body muted>Estimate before GST and extras.</Body>
      </Card>

      <ErrorText error={error ?? datesError} />
      <Button title={guest ? `Check in ${guest.name}` : 'Check in'} onPress={() => void submit()} busy={busy} disabled={!guest || !!datesError} />
    </Screen>
  );
}
