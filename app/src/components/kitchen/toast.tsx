import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, Text } from 'react-native';

/** Transient message state (auto-hides after `ms`). */
export function useToast(ms = 4000) {
  const [text, setText] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const hide = useCallback(() => setText(null), []);
  const show = useCallback(
    (m: string) => {
      setText(m);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => setText(null), ms);
    },
    [ms],
  );
  useEffect(() => () => clearTimeout(timer.current), []);
  return { text, show, hide };
}

/** Floating message pill. Render as a sibling of <Screen> inside a flex:1 View. */
export function Toast({ text, onPress }: { text: string | null; onPress: () => void }) {
  if (!text) return null;
  return (
    <Pressable onPress={onPress} style={styles.toast} accessibilityRole="alert">
      <Text style={styles.text}>{text}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  toast: {
    position: 'absolute',
    left: 16,
    right: 16,
    bottom: 24,
    alignSelf: 'center',
    maxWidth: 560,
    backgroundColor: '#1C2421',
    borderRadius: 12,
    paddingVertical: 12,
    paddingHorizontal: 16,
    elevation: 6,
    shadowColor: '#000',
    shadowOpacity: 0.2,
    shadowRadius: 8,
  },
  text: { color: '#fff', fontSize: 15, fontWeight: '600', textAlign: 'center' },
});
