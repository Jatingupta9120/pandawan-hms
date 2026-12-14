import { Pressable, Text, View } from 'react-native';

import { C, Dot, Icon, label, R, ROOM_COLORS, tint } from '@/components/ui';
import type { RoomBoardItem } from '@/lib/types';

/** Room board tile: white card, coloured status strip + dot (PMS housekeeping-board style). */
export function RoomTile({ room, width, onPress }: { room: RoomBoardItem; width: number; onPress: () => void }) {
  const color = ROOM_COLORS[room.status];
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Room ${room.number}, ${label(room.status)}`}
      onPress={onPress}
      style={({ pressed }) => ({
        width,
        minHeight: 96,
        backgroundColor: pressed ? C.subtle : C.card,
        borderRadius: R.md,
        borderWidth: 1,
        borderColor: C.border,
        borderTopWidth: 3,
        borderTopColor: color,
        paddingHorizontal: 10,
        paddingVertical: 8,
        gap: 3,
      })}>
      <View style={{ flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' }}>
        <Text style={{ color: C.text, fontSize: 18, fontWeight: '700', fontVariant: ['tabular-nums'] }}>{room.number}</Text>
        <View style={{ flexDirection: 'row', gap: 6, alignItems: 'center' }}>
          {room.dnd && <Icon name="moon" size={14} color={C.muted} />}
          {room.openRequests > 0 && (
            <View style={{ flexDirection: 'row', alignItems: 'center', gap: 2 }}>
              <Icon name="notifications" size={13} color={C.warn} />
              <Text style={{ fontSize: 12, fontWeight: '600', color: C.warn }}>{room.openRequests}</Text>
            </View>
          )}
        </View>
      </View>
      <Text style={{ color: C.muted, fontSize: 12 }} numberOfLines={1}>
        {room.type}
      </Text>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 5 }}>
        <Dot color={color} size={7} />
        <Text style={{ color, fontSize: 12, fontWeight: '600' }}>{label(room.status)}</Text>
      </View>
      {room.stay && (
        <Text style={{ color: C.text, fontSize: 13, fontWeight: '500' }} numberOfLines={1}>
          {room.stay.guestName}
        </Text>
      )}
      {room.arrival && (
        <View style={{ backgroundColor: tint(C.info, 0.08), borderRadius: 4, paddingHorizontal: 6, paddingVertical: 2, alignSelf: 'flex-start' }}>
          <Text style={{ color: C.info, fontSize: 11, fontWeight: '600' }} numberOfLines={1}>
            Arriving · {room.arrival.guestName}
          </Text>
        </View>
      )}
    </Pressable>
  );
}
