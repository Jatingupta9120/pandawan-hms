// Bookings: pending web bookings to confirm, upcoming list, and a 14-day room calendar.
import { router } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { View } from 'react-native';

import { ReservationSheet } from '@/components/frontdesk/ReservationSheet';
import { RoomCalendar } from '@/components/frontdesk/RoomCalendar';
import { RES_COLORS, ROOMS_PATH, today } from '@/components/frontdesk/shared';
import { Badge, Body, Button, C, Card, Chips, Empty, ErrorText, H2, label, Loading, Row, Screen } from '@/components/ui';
import { qs } from '@/lib/api';
import { addDays, formatDateRange, nights } from '@/lib/dates';
import { useLive } from '@/lib/live';
import type { Reservation, RoomBoardItem } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

const VIEWS = ['list', 'calendar'] as const;
type ViewMode = (typeof VIEWS)[number];
const CALENDAR_DAYS = 14;
const LIST_DAYS = 60;

export default function ReservationsScreen() {
  const day = today();
  const [view, setView] = useState<ViewMode>('list');
  const [selected, setSelected] = useState<{ res: Reservation; cancel?: boolean } | null>(null);
  const rooms = useFetch<RoomBoardItem[]>(ROOMS_PATH);
  const list = useFetch<Reservation[]>(`/api/reservations${qs({ from: day, to: addDays(day, LIST_DAYS) })}`);
  const reload = () => {
    void rooms.reload();
    void list.reload();
  };
  useLive(['rooms'], reload);

  const all = list.data ?? [];
  const pending = all.filter((r) => r.status === 'pending').sort((a, b) => a.checkInDate.localeCompare(b.checkInDate));
  const inHouse = all.filter((r) => r.status === 'checked_in');
  const upcoming = all.filter((r) => r.status === 'booked').sort((a, b) => a.checkInDate.localeCompare(b.checkInDate));
  const byDate = groupBy(upcoming, (r) => r.checkInDate);

  return (
    <Screen refreshing={list.loading && !!list.data} onRefresh={reload}>
      <Row style={{ justifyContent: 'space-between', flexWrap: 'wrap' }}>
        <Chips options={VIEWS} value={view} onChange={setView} />
        <Button small title="+ New" onPress={() => router.push('/reservation/new')} />
      </Row>
      <ErrorText error={list.error ?? rooms.error} />
      {!list.data && list.loading ? (
        <Loading />
      ) : view === 'calendar' ? (
        <View style={{ gap: 8 }}>
          <Row style={{ flexWrap: 'wrap' }}>
            {(['pending', 'booked', 'checked_in'] as const).map((s) => (
              <Badge key={s} text={label(s)} color={RES_COLORS[s]} />
            ))}
          </Row>
          <RoomCalendar rooms={rooms.data ?? []} reservations={all} start={day} days={CALENDAR_DAYS} onSelect={(res) => setSelected({ res })} />
        </View>
      ) : (
        <View style={{ gap: 12 }}>
          {pending.length > 0 && (
            <View style={{ gap: 8 }}>
              <H2>Pending web bookings ({pending.length})</H2>
              {pending.map((r) => (
                <ResCard key={r.id} res={r} onPress={() => setSelected({ res: r })}>
                  <Row>
                    <Button small title="Confirm…" onPress={() => setSelected({ res: r })} />
                    <Button small variant="secondary" title="Cancel…" onPress={() => setSelected({ res: r, cancel: true })} />
                  </Row>
                </ResCard>
              ))}
            </View>
          )}
          {inHouse.length > 0 && (
            <View style={{ gap: 8 }}>
              <H2>In house ({inHouse.length})</H2>
              {inHouse.map((r) => (
                <ResCard key={r.id} res={r} onPress={() => setSelected({ res: r })} />
              ))}
            </View>
          )}
          {byDate.length === 0 && pending.length === 0 && inHouse.length === 0 && <Empty text="No upcoming bookings" />}
          {byDate.map(([date, items]) => (
            <View key={date} style={{ gap: 8 }}>
              <H2>{dateHeading(date, day)}</H2>
              {items.map((r) => (
                <ResCard key={r.id} res={r} onPress={() => setSelected({ res: r })} />
              ))}
            </View>
          ))}
        </View>
      )}
      <ReservationSheet
        reservation={selected?.res ?? null}
        startCancel={selected?.cancel}
        rooms={rooms.data ?? []}
        all={all}
        onClose={() => setSelected(null)}
        onChanged={reload}
      />
    </Screen>
  );
}

function ResCard({ res, onPress, children }: { res: Reservation; onPress: () => void; children?: ReactNode }) {
  const n = nights(res.checkInDate, res.checkOutDate);
  return (
    <Card onPress={onPress}>
      <Row style={{ justifyContent: 'space-between' }}>
        <View style={{ flex: 1 }}>
          <Body bold>{res.guestName}</Body>
          <Body muted>
            {res.roomNumber ? `Room ${res.roomNumber}` : res.roomType} · {formatDateRange(res.checkInDate, res.checkOutDate)} · {n}N · {res.adults} adult
            {res.adults > 1 ? 's' : ''}
          </Body>
        </View>
        <View style={{ gap: 4, alignItems: 'flex-end' }}>
          <Badge text={label(res.status)} color={RES_COLORS[res.status]} />
          <Badge text={res.source === 'ota' ? 'OTA' : label(res.source)} color={C.muted} />
        </View>
      </Row>
      {children}
    </Card>
  );
}

function groupBy<T>(items: T[], key: (t: T) => string): [string, T[]][] {
  const m = new Map<string, T[]>();
  for (const it of items) m.set(key(it), [...(m.get(key(it)) ?? []), it]);
  return [...m.entries()];
}

function dateHeading(date: string, day: string): string {
  if (date === day) return 'Arriving today';
  if (date === addDays(day, 1)) return 'Tomorrow';
  if (date < day) return `Overdue · ${date}`;
  return new Date(`${date}T00:00:00`).toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short' });
}
