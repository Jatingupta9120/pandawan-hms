// Folio/invoice line list and GST totals card — shared by the stay folio and invoice screens.
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { Badge, Body, C, Card, H2, Icon, KV, Row, label } from '@/components/ui';
import { formatINR, formatRate } from '@/lib/money';
import type { FolioLine, SlabTotal, Totals } from '@/lib/types';

import { FOLIO_KIND_COLORS } from './colors';

export function FolioLines({
  lines,
  onDelete,
  title = 'Charges',
  note,
}: {
  lines: FolioLine[];
  onDelete?: (line: FolioLine) => void;
  title?: string;
  note?: string;
}) {
  return (
    <Card>
      <H2>{title}</H2>
      {note ? <Body muted>{note}</Body> : null}
      {lines.length === 0 ? <Body muted>No charges yet.</Body> : null}
      {lines.map((l) => (
        <Pressable
          key={l.ref}
          onLongPress={onDelete ? () => onDelete(l) : undefined}
          style={s.line}
          accessibilityHint={onDelete ? 'Long-press to delete' : undefined}>
          <View style={{ flex: 1, gap: 4 }}>
            <Text style={s.desc}>{l.description}</Text>
            <Row>
              <Badge text={label(l.kind)} color={FOLIO_KIND_COLORS[l.kind]} />
              {l.gstRateBp ? <Text style={s.meta}>GST {formatRate(l.gstRateBp)}</Text> : null}
            </Row>
          </View>
          <Text style={[s.amt, l.amountPaise < 0 && { color: C.danger }]}>{formatINR(l.amountPaise)}</Text>
          {onDelete ? (
            <Pressable onPress={() => onDelete(l)} hitSlop={10} style={s.trash} accessibilityLabel="Delete line">
              <Icon name="trash-outline" size={18} color={C.danger} />
            </Pressable>
          ) : null}
        </Pressable>
      ))}
    </Card>
  );
}

/** "CGST 2.5% on ₹7,000" — each half of the slab rate. */
function slabLines(slab: SlabTotal) {
  const half = formatRate(slab.rateBp / 2);
  const on = formatINR(slab.taxablePaise);
  return [
    { k: `CGST ${half} on ${on}`, v: formatINR(slab.cgstPaise) },
    { k: `SGST ${half} on ${on}`, v: formatINR(slab.sgstPaise) },
  ];
}

export function TotalsCard({ totals }: { totals: Totals }) {
  return (
    <Card>
      <KV k="Subtotal" v={formatINR(totals.subtotalPaise)} />
      {totals.slabs
        .filter((sl) => sl.rateBp > 0)
        .flatMap(slabLines)
        .map((x) => (
          <KV key={x.k} k={x.k} v={x.v} />
        ))}
      <View style={s.rule} />
      <KV k="Grand total" v={formatINR(totals.totalPaise)} strong />
    </Card>
  );
}

const s = StyleSheet.create({
  line: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: C.border,
  },
  desc: { fontSize: 15, color: C.text, fontWeight: '600' },
  meta: { fontSize: 12, color: C.muted },
  amt: { fontSize: 16, fontWeight: '700', color: C.text },
  trash: { padding: 6 },
  rule: { height: 1, backgroundColor: C.border, marginVertical: 4 },
});
