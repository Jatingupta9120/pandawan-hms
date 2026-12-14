// Shared UI kit. Screens use these instead of ad-hoc styles so the app looks consistent.
import Ionicons from '@expo/vector-icons/Ionicons';
import type { ComponentProps, ReactNode } from 'react';
import {
  ActivityIndicator,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
  type TextInputProps,
  type ViewStyle,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import type { OrderStatus, RequestStatus, RoomStatus } from '@/lib/types';

// Design tokens. One neutral family (cool slate) + one brand accent; status
// colours are used as text/dots on tinted backgrounds, never as big fills.
export const C = {
  bg: '#F3F4F6',
  card: '#FFFFFF',
  subtle: '#F9FAFB',
  text: '#111827',
  muted: '#6B7280',
  faint: '#9CA3AF',
  border: '#E5E7EB',
  primary: '#1F5C47',
  primaryText: '#FFFFFF',
  danger: '#B42318',
  warn: '#B54708',
  ok: '#067647',
  info: '#175CD3',
} as const;

export const R = { sm: 6, md: 8, lg: 12 } as const;

export const ROOM_COLORS: Record<RoomStatus, string> = {
  vacant: '#079455',
  occupied: '#1570EF',
  dirty: '#DC6803',
  maintenance: '#667085',
};

export const ORDER_COLORS: Record<OrderStatus, string> = {
  new: '#D92D20',
  preparing: '#DC6803',
  ready: '#079455',
  delivered: '#667085',
  cancelled: '#667085',
};

export const REQUEST_COLORS: Record<RequestStatus, string> = {
  open: '#D92D20',
  in_progress: '#DC6803',
  done: '#079455',
};

/** Light tinted background for a status colour (used behind pills, strips, rows). */
export function tint(hex: string, alpha = 0.1): string {
  const a = Math.round(alpha * 255).toString(16).padStart(2, '0');
  return `${hex}${a}`;
}

export type IconName = ComponentProps<typeof Ionicons>['name'];

/** Line icon (Ionicons outline set). Use instead of emoji. */
export function Icon({ name, size = 18, color = C.muted }: { name: IconName; size?: number; color?: string }) {
  return <Ionicons name={name} size={size} color={color} />;
}

/** Small coloured status dot. */
export function Dot({ color, size = 8 }: { color: string; size?: number }) {
  return <View style={{ width: size, height: size, borderRadius: size / 2, backgroundColor: color }} />;
}

/** Human label: "checked_in" -> "Checked in". */
export function label(s: string): string {
  const t = s.replace(/_/g, ' ');
  return t.charAt(0).toUpperCase() + t.slice(1);
}

type ScreenProps = {
  children: ReactNode;
  scroll?: boolean;
  refreshing?: boolean;
  onRefresh?: () => void;
  padded?: boolean;
};

/** Page container. Inside a navigator with a header, keep edges bottom-only. */
export function Screen({ children, scroll = true, refreshing = false, onRefresh, padded = true }: ScreenProps) {
  const pad = padded ? styles.pad : undefined;
  return (
    <SafeAreaView style={styles.screen} edges={['bottom']}>
      {scroll ? (
        <ScrollView
          contentContainerStyle={[pad, { gap: 12 }]}
          keyboardShouldPersistTaps="handled"
          refreshControl={onRefresh ? <RefreshControl refreshing={refreshing} onRefresh={onRefresh} /> : undefined}>
          {children}
        </ScrollView>
      ) : (
        <View style={[{ flex: 1, gap: 12 }, pad]}>{children}</View>
      )}
    </SafeAreaView>
  );
}

export function Card({ children, style, onPress }: { children: ReactNode; style?: ViewStyle; onPress?: () => void }) {
  if (onPress)
    return (
      <Pressable onPress={onPress} style={({ pressed }) => [styles.card, style, pressed && { opacity: 0.7 }]}>
        {children}
      </Pressable>
    );
  return <View style={[styles.card, style]}>{children}</View>;
}

export function Title({ children }: { children: ReactNode }) {
  return <Text style={styles.title}>{children}</Text>;
}

export function H2({ children }: { children: ReactNode }) {
  return <Text style={styles.h2}>{children}</Text>;
}

export function Body({ children, muted, bold }: { children: ReactNode; muted?: boolean; bold?: boolean }) {
  return <Text style={[styles.body, muted && { color: C.muted }, bold && { fontWeight: '700' }]}>{children}</Text>;
}

export function Row({ children, style }: { children: ReactNode; style?: ViewStyle }) {
  return <View style={[styles.row, style]}>{children}</View>;
}

type ButtonProps = {
  title: string;
  onPress: () => void;
  variant?: 'primary' | 'secondary' | 'danger';
  busy?: boolean;
  disabled?: boolean;
  small?: boolean;
};

export function Button({ title, onPress, variant = 'primary', busy, disabled, small }: ButtonProps) {
  const off = disabled || busy;
  const bg = variant === 'primary' ? C.primary : variant === 'danger' ? C.danger : C.card;
  const fg = variant === 'secondary' ? C.text : C.primaryText;
  const bc = variant === 'secondary' ? C.border : bg;
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      disabled={off}
      style={({ pressed }) => [
        styles.btn,
        small && styles.btnSmall,
        { backgroundColor: bg, borderColor: bc },
        pressed && { opacity: 0.85, transform: [{ scale: 0.99 }] },
        off && { opacity: 0.45 },
      ]}>
      {busy ? <ActivityIndicator color={fg} /> : <Text style={[styles.btnText, { color: fg }]}>{title}</Text>}
    </Pressable>
  );
}

export function Field({ label: l, ...props }: TextInputProps & { label: string }) {
  return (
    <View style={{ gap: 4 }}>
      <Text style={styles.label}>{l}</Text>
      <TextInput placeholderTextColor={C.muted} style={styles.input} {...props} />
    </View>
  );
}

/** Horizontal single-choice chips (status filters, payment mode, id type...). */
export function Chips<T extends string>({
  options,
  value,
  onChange,
  format = label,
}: {
  options: readonly T[];
  value: T | undefined;
  onChange: (v: T) => void;
  format?: (v: T) => string;
}) {
  return (
    <View style={[styles.row, { flexWrap: 'wrap' }]}>
      {options.map((o) => (
        <Pressable
          key={o}
          onPress={() => onChange(o)}
          style={[styles.chip, value === o && { backgroundColor: tint(C.primary, 0.08), borderColor: C.primary }]}>
          <Text style={{ color: value === o ? C.primary : C.text, fontWeight: value === o ? '600' : '500', fontSize: 14 }}>
            {format(o)}
          </Text>
        </Pressable>
      ))}
    </View>
  );
}

/** Status pill: tinted background, coloured dot and text (PMS-style). */
export function Badge({ text, color }: { text: string; color: string }) {
  return (
    <View style={[styles.badge, { backgroundColor: tint(color, 0.1) }]}>
      <Dot color={color} size={6} />
      <Text style={[styles.badgeText, { color }]}>{text}</Text>
    </View>
  );
}

export function ErrorText({ error }: { error?: string | null }) {
  if (!error) return null;
  return <Text style={{ color: C.danger }}>{error}</Text>;
}

export function Loading() {
  return <ActivityIndicator style={{ marginTop: 32 }} color={C.primary} />;
}

export function Empty({ text }: { text: string }) {
  return <Text style={[styles.body, { color: C.muted, textAlign: 'center', marginTop: 32 }]}>{text}</Text>;
}

/** Label/value line, e.g. on folio and invoice screens. */
export function KV({ k, v, strong }: { k: string; v: string; strong?: boolean }) {
  return (
    <Row style={{ justifyContent: 'space-between' }}>
      <Text style={[styles.body, { color: C.muted }, strong && { color: C.text, fontWeight: '700' }]}>{k}</Text>
      <Text style={[styles.body, strong && { fontWeight: '700' }]}>{v}</Text>
    </Row>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: C.bg },
  pad: { padding: 16, paddingBottom: 24 },
  card: { backgroundColor: C.card, borderRadius: R.md, padding: 14, borderWidth: StyleSheet.hairlineWidth, borderColor: C.border, gap: 6 },
  title: { fontSize: 20, fontWeight: '600', color: C.text, letterSpacing: -0.3 },
  h2: { fontSize: 16, fontWeight: '600', color: C.text, marginTop: 4 },
  body: { fontSize: 15, color: C.text, fontVariant: ['tabular-nums'] },
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  btn: { minHeight: 44, paddingHorizontal: 16, borderRadius: R.md, alignItems: 'center', justifyContent: 'center', borderWidth: 1 },
  btnSmall: { minHeight: 34, paddingHorizontal: 12 },
  btnText: { fontSize: 15, fontWeight: '600' },
  label: { fontSize: 13, color: C.muted, fontWeight: '500' },
  input: {
    backgroundColor: C.card,
    borderWidth: 1,
    borderColor: C.border,
    borderRadius: R.md,
    paddingHorizontal: 12,
    minHeight: 44,
    fontSize: 16,
    color: C.text,
  },
  chip: { borderWidth: 1, borderColor: C.border, borderRadius: R.sm, paddingHorizontal: 12, paddingVertical: 7, backgroundColor: C.card },
  badge: { flexDirection: 'row', alignItems: 'center', gap: 5, borderRadius: R.sm, paddingHorizontal: 8, paddingVertical: 3, alignSelf: 'flex-start' },
  badgeText: { fontSize: 12, fontWeight: '600' },
});
