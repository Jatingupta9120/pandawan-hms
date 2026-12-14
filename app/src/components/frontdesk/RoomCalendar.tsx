// Room × date grid: rooms as rows, the next N days as columns, cells colored by reservation status.
import { Pressable, ScrollView, Text, View } from 'react-native';

import { C } from '@/components/ui';
import { addDays } from '@/lib/dates';
import type { Reservation, RoomBoardItem } from '@/lib/types';

import { ACTIVE_RES_STATUSES, coversDate, RES_COLORS } from './shared';

const CELL_W = 56;
const CELL_H = 46;
const HEAD_W = 76;
const WEEKDAY = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'];

type Props = {
  rooms: readonly RoomBoardItem[];
  reservations: readonly Reservation[];
  start: string;
  days: number;
  onSelect: (r: Reservation) => void;
};

export function RoomCalendar({ rooms, reservations, start, days, onSelect }: Props) {
  const dates = Array.from({ length: days }, (_, i) => addDays(start, i));
  const active = reservations.filter((r) => ACTIVE_RES_STATUSES.includes(r.status));
  const unassigned = active.filter((r) => !r.roomId);
  const rows: { key: string; title: string; sub: string; items: Reservation[] }[] = rooms.map((room) => ({
    key: String(room.id),
    title: room.number,
    sub: room.type,
    items: active.filter((r) => r.roomId === room.id),
  }));
  if (unassigned.length) rows.push({ key: 'none', title: 'No room', sub: 'unassigned', items: unassigned });

  return (
    <View style={{ flexDirection: 'row', borderWidth: 1, borderColor: C.border, borderRadius: 10, overflow: 'hidden', backgroundColor: C.card }}>
      <View>
        <View style={[cellBase, { width: HEAD_W, height: CELL_H }]} />
        {rows.map((row) => (
          <View key={row.key} style={[cellBase, { width: HEAD_W, height: CELL_H, alignItems: 'flex-start', paddingLeft: 8 }]}>
            <Text style={{ fontWeight: '700', color: C.text }}>{row.title}</Text>
            <Text style={{ fontSize: 10, color: C.muted }} numberOfLines={1}>
              {row.sub}
            </Text>
          </View>
        ))}
      </View>
      <ScrollView horizontal>
        <View>
          <View style={{ flexDirection: 'row' }}>
            {dates.map((d) => {
              const dow = new Date(`${d}T00:00:00`).getDay();
              return (
                <View key={d} style={[cellBase, { width: CELL_W, height: CELL_H, backgroundColor: dow === 0 || dow === 6 ? '#EEF2EF' : C.card }]}>
                  <Text style={{ fontSize: 10, color: C.muted }}>{WEEKDAY[dow]}</Text>
                  <Text style={{ fontWeight: '700', color: C.text }}>{d.slice(8)}</Text>
                </View>
              );
            })}
          </View>
          {rows.map((row) => (
            <View key={row.key} style={{ flexDirection: 'row' }}>
              {dates.map((d, i) => {
                const hits = row.items.filter((r) => coversDate(r, d));
                const res = hits[0];
                if (!res) return <View key={d} style={[cellBase, { width: CELL_W, height: CELL_H }]} />;
                const first = res.checkInDate === d || i === 0;
                return (
                  <Pressable
                    key={d}
                    accessibilityLabel={`${res.guestName} ${d}`}
                    onPress={() => onSelect(res)}
                    style={[cellBase, { width: CELL_W, height: CELL_H, backgroundColor: RES_COLORS[res.status], alignItems: 'flex-start', paddingLeft: 4 }]}>
                    <Text style={{ color: '#fff', fontSize: 11, fontWeight: '700' }} numberOfLines={2}>
                      {hits.length > 1 ? `${hits.length} bookings` : first ? res.guestName : ''}
                    </Text>
                  </Pressable>
                );
              })}
            </View>
          ))}
        </View>
      </ScrollView>
    </View>
  );
}

const cellBase = {
  borderRightWidth: 1,
  borderBottomWidth: 1,
  borderColor: C.border,
  alignItems: 'center',
  justifyContent: 'center',
} as const;
