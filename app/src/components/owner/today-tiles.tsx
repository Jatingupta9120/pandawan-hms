// Owner › Today: stat tiles from /api/reports/today.
import { StyleSheet, Text, View } from 'react-native';

import { C } from '@/components/ui';
import { formatINR } from '@/lib/money';
import type { TodayReport } from '@/lib/types';

type Tile = { label: string; value: string; sub?: string; color?: string };

function tilesFor(r: TodayReport): Tile[] {
  const sellable = r.rooms.total - r.rooms.maintenance;
  const occ = sellable > 0 ? Math.round((r.rooms.occupied / sellable) * 100) : 0;
  return [
    {
      label: 'Occupancy',
      value: `${occ}%`,
      sub: `${r.rooms.occupied}/${sellable} occupied · ${r.rooms.vacant} vacant · ${r.rooms.dirty} dirty · ${r.rooms.maintenance} maint.`,
      color: C.info,
    },
    { label: 'Revenue today', value: formatINR(r.revenueTodayPaise), sub: `${r.invoicesToday} invoice${r.invoicesToday === 1 ? '' : 's'}`, color: C.ok },
    { label: 'Arrivals', value: String(r.arrivals) },
    { label: 'Departures', value: String(r.departures) },
    { label: 'Pending web bookings', value: String(r.pendingWebBookings), color: r.pendingWebBookings ? C.warn : undefined },
    { label: 'Open orders', value: String(r.openOrders), color: r.openOrders ? C.warn : undefined },
    { label: 'Open requests', value: String(r.openRequests), color: r.openRequests ? C.warn : undefined },
    { label: 'Invoices today', value: String(r.invoicesToday) },
  ];
}

export function TodayTiles({ report }: { report: TodayReport }) {
  return (
    <View style={s.grid}>
      {tilesFor(report).map((t) => (
        <View key={t.label} style={s.tile}>
          <Text style={s.label}>{t.label}</Text>
          <Text style={[s.value, t.color ? { color: t.color } : null]}>{t.value}</Text>
          {t.sub ? <Text style={s.sub}>{t.sub}</Text> : null}
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  tile: {
    flexGrow: 1,
    flexBasis: 150,
    backgroundColor: C.card,
    borderRadius: 12,
    borderWidth: 1,
    borderColor: C.border,
    padding: 14,
    gap: 4,
  },
  label: { fontSize: 13, color: C.muted, fontWeight: '600' },
  value: { fontSize: 26, fontWeight: '800', color: C.text },
  sub: { fontSize: 12, color: C.muted },
});
