// Folio action forms for an active stay: add charge, add discount, check out.
import { useRef, useState } from 'react';

import { Body, Button, Card, Chips, ErrorText, Field, H2, Row } from '@/components/ui';
import { api, newKey } from '@/lib/api';
import { rupeesToPaise } from '@/lib/money';
import { useAction } from '@/lib/use-fetch';
import { PAYMENT_MODES, type FolioLine, type Invoice, type PaymentMode } from '@/lib/types';

import { formatMode, GSTIN_RE } from './format';

type LineFormProps = { stayId: number; onDone: () => void; onCancel: () => void };

/** Amount text → positive paise, or an error message. */
function parseAmount(text: string): { paise: number; error?: string } {
  const paise = rupeesToPaise(text);
  if (!Number.isFinite(paise) || paise <= 0) return { paise: 0, error: 'Enter an amount in rupees, e.g. 450 or 450.50' };
  return { paise };
}

export function ChargeForm({ stayId, onDone, onCancel }: LineFormProps) {
  const [description, setDescription] = useState('');
  const [amount, setAmount] = useState('');
  const key = useRef(newKey());
  const action = useAction(async () => {
    const { paise, error } = parseAmount(amount);
    if (!description.trim()) throw new Error('Enter a description');
    if (error) throw new Error(error);
    await api.post<FolioLine>(
      `/api/stays/${stayId}/charges`,
      { kind: 'service', description: description.trim(), amountPaise: paise },
      { idempotencyKey: key.current },
    );
    key.current = newKey();
    onDone();
  });
  return (
    <Card>
      <H2>Add charge</H2>
      <Field label="Description" value={description} onChangeText={setDescription} placeholder="Laundry, airport drop…" />
      <Field label="Amount (₹)" value={amount} onChangeText={setAmount} keyboardType="decimal-pad" placeholder="0.00" />
      <ErrorText error={action.error} />
      <Row>
        <Button title="Add charge" onPress={() => void action.run()} busy={action.busy} />
        <Button title="Cancel" variant="secondary" onPress={onCancel} disabled={action.busy} />
      </Row>
    </Card>
  );
}

export function DiscountForm({ stayId, onDone, onCancel }: LineFormProps) {
  const [amount, setAmount] = useState('');
  const [reason, setReason] = useState('');
  const key = useRef(newKey());
  const action = useAction(async () => {
    const { paise, error } = parseAmount(amount);
    if (error) throw new Error(error);
    if (!reason.trim()) throw new Error('A reason is required for every discount');
    await api.post<FolioLine>(
      `/api/stays/${stayId}/discount`,
      { amountPaise: paise, reason: reason.trim() },
      { idempotencyKey: key.current },
    );
    key.current = newKey();
    onDone();
  });
  return (
    <Card>
      <H2>Add discount</H2>
      <Body muted>Discounts are recorded in the owner&apos;s audit log with your name.</Body>
      <Field label="Discount amount (₹)" value={amount} onChangeText={setAmount} keyboardType="decimal-pad" placeholder="0.00" />
      <Field label="Reason (required)" value={reason} onChangeText={setReason} placeholder="Long stay, service issue…" />
      <ErrorText error={action.error} />
      <Row>
        <Button title="Add discount" onPress={() => void action.run()} busy={action.busy} />
        <Button title="Cancel" variant="secondary" onPress={onCancel} disabled={action.busy} />
      </Row>
    </Card>
  );
}

export function CheckoutForm({
  stayId,
  guestName,
  onDone,
  onCancel,
}: {
  stayId: number;
  guestName: string;
  onDone: (invoice: Invoice) => void;
  onCancel: () => void;
}) {
  const [billToName, setBillToName] = useState(guestName);
  const [gstin, setGstin] = useState('');
  const [mode, setMode] = useState<PaymentMode | undefined>();
  // Checkout is naturally idempotent (one invoice per stay), so no idempotency key.
  const action = useAction(async () => {
    const g = gstin.trim().toUpperCase();
    if (!mode) throw new Error('Choose a payment mode');
    if (g && !GSTIN_RE.test(g)) throw new Error('GSTIN must be 15 characters, e.g. 32ABCDE1234F1Z5');
    const inv = await api.post<Invoice>(`/api/stays/${stayId}/checkout`, {
      billToName: billToName.trim() || guestName,
      billToGstin: g || undefined,
      paymentMode: mode,
    });
    onDone(inv);
  });
  return (
    <Card>
      <H2>Check out</H2>
      <Body muted>Room nights are posted now, the invoice is frozen, and the room goes to housekeeping.</Body>
      <Field label="Bill to" value={billToName} onChangeText={setBillToName} />
      <Field
        label="GSTIN (optional, business guests)"
        value={gstin}
        onChangeText={setGstin}
        autoCapitalize="characters"
        maxLength={15}
        placeholder="32ABCDE1234F1Z5"
      />
      <Body muted>Payment mode</Body>
      <Chips options={PAYMENT_MODES} value={mode} onChange={setMode} format={formatMode} />
      <ErrorText error={action.error} />
      <Row>
        <Button title="Check out & invoice" onPress={() => void action.run()} busy={action.busy} disabled={!mode} />
        <Button title="Cancel" variant="secondary" onPress={onCancel} disabled={action.busy} />
      </Row>
    </Card>
  );
}
