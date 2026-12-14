import { useEffect, useState } from 'react';
import { Animated, Platform, Pressable, StyleSheet, Text } from 'react-native';

import { ORDER_COLORS } from '@/components/ui';

/** Flashing "New order!" banner shown until tapped. */
export function NewOrderBanner({ count, onPress }: { count: number; onPress: () => void }) {
  const [opacity] = useState(() => new Animated.Value(1));
  useEffect(() => {
    if (count === 0) return;
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(opacity, { toValue: 0.35, duration: 450, useNativeDriver: Platform.OS !== 'web' }),
        Animated.timing(opacity, { toValue: 1, duration: 450, useNativeDriver: Platform.OS !== 'web' }),
      ]),
    );
    loop.start();
    return () => {
      loop.stop();
      opacity.setValue(1);
    };
  }, [count, opacity]);

  if (count === 0) return null;
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel="Acknowledge new orders">
      <Animated.View style={[styles.banner, { opacity }]}>
        <Text style={styles.text}>New order{count > 1 ? `s (${count})` : ''} · tap to dismiss</Text>
        <Text style={styles.sub}>Tap to acknowledge</Text>
      </Animated.View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  banner: { backgroundColor: ORDER_COLORS.new, borderRadius: 12, paddingVertical: 14, paddingHorizontal: 16, alignItems: 'center' },
  text: { color: '#fff', fontSize: 24, fontWeight: '800' },
  sub: { color: '#fff', fontSize: 13, opacity: 0.9 },
});
