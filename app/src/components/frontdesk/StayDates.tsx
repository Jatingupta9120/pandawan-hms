// Check-in / check-out date entry with quick "+n nights" chips.
import { Pressable, Text, View } from 'react-native';

import { C, Field } from '@/components/ui';
import { addDays, nights } from '@/lib/dates';

import { isValidDate } from './shared';

const QUICK_NIGHTS = [1, 2, 3, 5, 7] as const;

type Props = {
  checkIn: string;
  checkOut: string;
  onChange: (v: { checkIn: string; checkOut: string }) => void;
  /** Walk-ins check in today: hide the check-in field. */
  fixedCheckIn?: boolean;
};

/** Returns an error message or null. */
export function validateDates(checkIn: string, checkOut: string): string | null {
  if (!isValidDate(checkIn)) return 'Check-in date must be YYYY-MM-DD';
  if (!isValidDate(checkOut)) return 'Check-out date must be YYYY-MM-DD';
  if (nights(checkIn, checkOut) < 1) return 'Check-out must be after check-in';
  return null;
}

export function StayDates({ checkIn, checkOut, onChange, fixedCheckIn }: Props) {
  const n = isValidDate(checkIn) && isValidDate(checkOut) ? nights(checkIn, checkOut) : 0;
  return (
    <View style={{ gap: 10 }}>
      {!fixedCheckIn && (
        <Field
          label="Check-in (YYYY-MM-DD)"
          value={checkIn}
          onChangeText={(v) => onChange({ checkIn: v, checkOut: isValidDate(v) && n > 0 ? addDays(v, n) : checkOut })}
          autoCapitalize="none"
        />
      )}
      <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: 8 }}>
        {QUICK_NIGHTS.map((q) => {
          const on = n === q;
          return (
            <Pressable
              key={q}
              disabled={!isValidDate(checkIn)}
              onPress={() => onChange({ checkIn, checkOut: addDays(checkIn, q) })}
              style={{ paddingHorizontal: 14, paddingVertical: 10, borderRadius: 999, borderWidth: 1, borderColor: on ? C.primary : C.border, backgroundColor: on ? C.primary : C.card }}>
              <Text style={{ color: on ? C.primaryText : C.text, fontWeight: '600' }}>
                +{q} night{q > 1 ? 's' : ''}
              </Text>
            </Pressable>
          );
        })}
      </View>
      <Field label="Check-out (YYYY-MM-DD)" value={checkOut} onChangeText={(v) => onChange({ checkIn, checkOut: v })} autoCapitalize="none" />
      <Text style={{ color: C.muted }}>{n > 0 ? `${n} night${n > 1 ? 's' : ''}` : 'Pick a check-out date after check-in'}</Text>
    </View>
  );
}
