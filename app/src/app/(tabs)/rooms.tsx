// Visual room status board: colored tiles, status filter chips with counts, live updates.
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, useWindowDimensions, View } from 'react-native';

import { RoomTile } from '@/components/frontdesk/RoomTile';
import { ROOMS_PATH } from '@/components/frontdesk/shared';
import { C, Dot, Empty, ErrorText, label, Loading, R, ROOM_COLORS, Screen, tint } from '@/components/ui';
import { useLive } from '@/lib/live';
import { ROOM_STATUSES, type RoomBoardItem, type RoomStatus } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

const GAP = 10;
const SHORT: Partial<Record<RoomStatus, string>> = { maintenance: 'Maint' };

export default function RoomsScreen() {
  const { data, error, loading, reload } = useFetch<RoomBoardItem[]>(ROOMS_PATH);
  const [filter, setFilter] = useState<RoomStatus | null>(null);
  const { width } = useWindowDimensions();
  useLive(['rooms', 'requests'], () => void reload());

  const rooms = data ?? [];
  const cols = width >= 1100 ? 6 : width >= 600 ? 4 : 3;
  const tileW = Math.floor((width - 32 - GAP * (cols - 1)) / cols);
  const shown = filter ? rooms.filter((r) => r.status === filter) : rooms;

  return (
    <Screen refreshing={loading && !!data} onRefresh={() => void reload()}>
      {/* Status summary bar: tap a segment to filter (tap again to clear). */}
      <View style={{ flexDirection: 'row', backgroundColor: C.card, borderRadius: R.md, borderWidth: 1, borderColor: C.border, overflow: 'hidden' }}>
        {ROOM_STATUSES.map((s, i) => {
          const on = filter === s;
          const n = rooms.filter((r) => r.status === s).length;
          return (
            <Pressable
              key={s}
              accessibilityRole="button"
              accessibilityState={{ selected: on }}
              onPress={() => setFilter(on ? null : s)}
              style={{
                flex: 1,
                paddingVertical: 10,
                paddingHorizontal: 10,
                gap: 2,
                borderLeftWidth: i ? 1 : 0,
                borderLeftColor: C.border,
                backgroundColor: on ? tint(ROOM_COLORS[s], 0.08) : C.card,
                borderBottomWidth: 2,
                borderBottomColor: on ? ROOM_COLORS[s] : 'transparent',
              }}>
              <View style={{ flexDirection: 'row', alignItems: 'center', gap: 5 }}>
                <Dot color={ROOM_COLORS[s]} size={7} />
                <Text style={{ fontSize: 12, color: C.muted, fontWeight: '500' }} numberOfLines={1}>
                  {SHORT[s] ?? label(s)}
                </Text>
              </View>
              <Text style={{ fontSize: 20, fontWeight: '600', color: C.text, fontVariant: ['tabular-nums'] }}>{n}</Text>
            </Pressable>
          );
        })}
      </View>
      <ErrorText error={error} />
      {!data && loading ? (
        <Loading />
      ) : shown.length === 0 ? (
        <Empty text={filter ? `No ${label(filter).toLowerCase()} rooms` : 'No rooms'} />
      ) : (
        <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: GAP }}>
          {shown.map((r) => (
            <RoomTile key={r.id} room={r} width={tileW} onPress={() => router.push(`/room/${r.id}`)} />
          ))}
        </View>
      )}
    </Screen>
  );
}
