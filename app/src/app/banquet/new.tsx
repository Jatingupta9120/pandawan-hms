// New banquet booking with live estimate.
import { router } from 'expo-router';
import { useRef, useState } from 'react';

import { BANQUET_GST_BP, banquetSubtotal, gstOn } from '@/components/billing/banquet-math';
import { GSTIN_RE } from '@/components/billing/format';
import { Body, Button, Card, Chips, ErrorText, Field, H2, KV, Screen } from '@/components/ui';
import { api, newKey } from '@/lib/api';
import { addDays, isoDate } from '@/lib/dates';
import { formatINR, formatRate, rupeesToPaise } from '@/lib/money';
import type { Banquet, NewBanquet } from '@/lib/types';
import { useAction } from '@/lib/use-fetch';

const QUICK_DATES = { Today: 0, Tomorrow: 1, '+1 week': 7, '+1 month': 30 } as const;
type Quick = keyof typeof QUICK_DATES;
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

/** Blank → 0; otherwise rupees → paise (NaN if invalid). */
const optionalPaise = (t: string) => (t.trim() ? rupeesToPaise(t) : 0);

export default function NewBanquetScreen() {
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [gstin, setGstin] = useState('');
  const [date, setDate] = useState(isoDate());
  const [hall, setHall] = useState('');
  const [plates, setPlates] = useState('');
  const [perPlate, setPerPlate] = useState('');
  const [extras, setExtras] = useState('');
  const key = useRef(newKey());

  const draft: NewBanquet = {
    customerName: name.trim(),
    customerPhone: phone.trim(),
    customerGstin: gstin.trim().toUpperCase(),
    eventDate: date.trim(),
    hallPaise: optionalPaise(hall),
    plates: plates.trim() ? Number(plates) : 0,
    perPlatePaise: optionalPaise(perPlate),
    extrasPaise: optionalPaise(extras),
  };
  const amountsValid =
    [draft.hallPaise, draft.perPlatePaise, draft.extrasPaise].every(Number.isFinite) &&
    Number.isInteger(draft.plates) &&
    draft.plates >= 0;
  const subtotal = amountsValid ? banquetSubtotal(draft) : 0;

  const save = useAction(async () => {
    if (!draft.customerName) throw new Error('Enter the customer name');
    if (!draft.customerPhone) throw new Error('Enter a phone number');
    if (!DATE_RE.test(draft.eventDate) || Number.isNaN(Date.parse(draft.eventDate))) throw new Error('Event date must be YYYY-MM-DD');
    if (draft.customerGstin && !GSTIN_RE.test(draft.customerGstin)) throw new Error('GSTIN must be 15 characters');
    if (!amountsValid) throw new Error('Check the amounts: rupees like 1500 or 1500.50, plates a whole number');
    if (subtotal <= 0) throw new Error('Enter at least one charge');
    await api.post<Banquet>('/api/banquets', draft, { idempotencyKey: key.current });
    key.current = newKey();
    router.back();
  });

  const quick = (Object.keys(QUICK_DATES) as Quick[]).find((q) => addDays(isoDate(), QUICK_DATES[q]) === date);

  return (
    <Screen>
      <Card>
        <H2>Customer</H2>
        <Field label="Customer name" value={name} onChangeText={setName} />
        <Field label="Phone" value={phone} onChangeText={setPhone} keyboardType="phone-pad" />
        <Field label="GSTIN (optional)" value={gstin} onChangeText={setGstin} autoCapitalize="characters" maxLength={15} />
      </Card>
      <Card>
        <H2>Event</H2>
        <Field label="Event date (YYYY-MM-DD)" value={date} onChangeText={setDate} placeholder="2026-12-31" />
        <Chips
          options={Object.keys(QUICK_DATES) as Quick[]}
          value={quick}
          onChange={(q) => setDate(addDays(isoDate(), QUICK_DATES[q]))}
          format={(q) => q}
        />
        <Field label="Hall rental (₹)" value={hall} onChangeText={setHall} keyboardType="decimal-pad" placeholder="0" />
        <Field label="Plates" value={plates} onChangeText={setPlates} keyboardType="number-pad" placeholder="0" />
        <Field label="Per plate (₹)" value={perPlate} onChangeText={setPerPlate} keyboardType="decimal-pad" placeholder="0" />
        <Field label="Extras (₹)" value={extras} onChangeText={setExtras} keyboardType="decimal-pad" placeholder="Decor, DJ…" />
      </Card>
      <Card>
        <KV k="Estimated total" v={formatINR(subtotal)} strong />
        <KV k={`+ GST ${formatRate(BANQUET_GST_BP)}`} v={formatINR(gstOn(subtotal))} />
        <KV k="Estimated with GST" v={formatINR(subtotal + gstOn(subtotal))} />
        {!amountsValid ? <Body muted>Fix the amounts above to see the estimate.</Body> : null}
      </Card>
      <ErrorText error={save.error} />
      <Button title="Book banquet" onPress={() => void save.run()} busy={save.busy} />
    </Screen>
  );
}
