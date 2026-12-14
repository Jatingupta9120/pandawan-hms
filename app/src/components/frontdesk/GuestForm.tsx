// Controlled guest fields, used for "New guest" (check-in, new booking) and guest edit.
import { Text, View } from 'react-native';

import { C, Chips, Field, label } from '@/components/ui';
import { ID_TYPES, type IdType, type NewGuest } from '@/lib/types';

export type GuestDraft = Required<NewGuest>;

export const EMPTY_GUEST: GuestDraft = { name: '', phone: '', email: '', address: '', idType: '', idNumber: '', gstin: '' };

export function draftFrom(g: Partial<NewGuest>): GuestDraft {
  return { ...EMPTY_GUEST, ...g } as GuestDraft;
}

/** Returns an error message, or null when the draft can be saved. */
export function validateGuest(d: GuestDraft): string | null {
  if (!d.name.trim()) return 'Name is required';
  if (d.phone.replace(/\D/g, '').length < 10) return 'Enter a valid phone number (10+ digits)';
  if (d.email && !/^\S+@\S+\.\S+$/.test(d.email.trim())) return 'Email looks wrong';
  if (d.gstin && !/^[0-9A-Z]{15}$/.test(d.gstin.trim().toUpperCase())) return 'GSTIN must be 15 characters';
  return null;
}

export function cleanGuest(d: GuestDraft): GuestDraft {
  return {
    name: d.name.trim(),
    phone: d.phone.trim(),
    email: d.email.trim(),
    address: d.address.trim(),
    idType: d.idType,
    idNumber: d.idNumber.trim(),
    gstin: d.gstin.trim().toUpperCase(),
  };
}

export function GuestForm({ value, onChange }: { value: GuestDraft; onChange: (d: GuestDraft) => void }) {
  const set = <K extends keyof GuestDraft>(k: K) => (v: GuestDraft[K]) => onChange({ ...value, [k]: v });
  return (
    <View style={{ gap: 10 }}>
      <Field label="Name *" value={value.name} onChangeText={set('name')} autoCapitalize="words" />
      <Field label="Phone *" value={value.phone} onChangeText={set('phone')} keyboardType="phone-pad" />
      <Field label="Email" value={value.email} onChangeText={set('email')} keyboardType="email-address" autoCapitalize="none" />
      <Field label="Address" value={value.address} onChangeText={set('address')} multiline />
      <View style={{ gap: 4 }}>
        <Text style={{ fontSize: 13, color: C.muted, fontWeight: '600' }}>ID type</Text>
        <Chips<IdType>
          options={ID_TYPES}
          value={value.idType || undefined}
          onChange={(t) => set('idType')(value.idType === t ? '' : t)}
          format={(t) => (t === 'dl' ? 'Driving licence' : label(t))}
        />
      </View>
      <Field label="ID number" value={value.idNumber} onChangeText={set('idNumber')} autoCapitalize="characters" />
      <Field label="GSTIN (for company bills)" value={value.gstin} onChangeText={set('gstin')} autoCapitalize="characters" />
    </View>
  );
}
