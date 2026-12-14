import { Pressable, Text, View } from 'react-native';

import { C } from '@/components/ui';

/** Big +/- counter (adults). */
export function Stepper({ label, value, onChange, min = 1, max = 10 }: { label: string; value: number; onChange: (n: number) => void; min?: number; max?: number }) {
  const btn = (txt: string, next: number, off: boolean) => (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${txt === '+' ? 'Increase' : 'Decrease'} ${label}`}
      disabled={off}
      onPress={() => onChange(next)}
      style={{ width: 48, height: 48, borderRadius: 10, borderWidth: 1.5, borderColor: C.primary, alignItems: 'center', justifyContent: 'center', opacity: off ? 0.4 : 1 }}>
      <Text style={{ fontSize: 22, fontWeight: '700', color: C.primary }}>{txt}</Text>
    </Pressable>
  );
  return (
    <View style={{ gap: 4 }}>
      <Text style={{ fontSize: 13, color: C.muted, fontWeight: '600' }}>{label}</Text>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 16 }}>
        {btn('−', value - 1, value <= min)}
        <Text style={{ fontSize: 20, fontWeight: '700', color: C.text, minWidth: 28, textAlign: 'center' }}>{value}</Text>
        {btn('+', value + 1, value >= max)}
      </View>
    </View>
  );
}
