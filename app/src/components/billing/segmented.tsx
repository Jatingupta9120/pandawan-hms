import { Pressable, StyleSheet, Text, View } from 'react-native';

import { C } from '@/components/ui';

/** Full-width segmented control for switching sections of a screen. */
export function Segmented<T extends string>({
  options,
  value,
  onChange,
  format,
}: {
  options: readonly T[];
  value: T;
  onChange: (v: T) => void;
  format?: (v: T) => string;
}) {
  return (
    <View style={s.wrap}>
      {options.map((o) => {
        const on = o === value;
        return (
          <Pressable
            key={o}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            onPress={() => onChange(o)}
            style={[s.seg, on && s.on]}>
            <Text style={[s.text, on && { color: C.primaryText }]}>{format ? format(o) : o}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const s = StyleSheet.create({
  wrap: { flexDirection: 'row', borderWidth: 1.5, borderColor: C.primary, borderRadius: 10, overflow: 'hidden' },
  seg: { flex: 1, paddingVertical: 11, alignItems: 'center', backgroundColor: C.card },
  on: { backgroundColor: C.primary },
  text: { fontSize: 15, fontWeight: '700', color: C.primary },
});
