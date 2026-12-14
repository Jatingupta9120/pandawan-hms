import { setAudioModeAsync, useAudioPlayer } from 'expo-audio';
import * as Haptics from 'expo-haptics';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Platform } from 'react-native';

const BEEP = require('../../../assets/sounds/new-order.wav');

/** Re-beep while a new-order alert is still unacknowledged. */
const REPEAT_MS = 30_000;
/** Web needs a user gesture before audio can play. */
const SOUND_DEFAULT = Platform.OS !== 'web';

/**
 * New-order alert for the kitchen tablet: loud beep (plays in silent mode),
 * haptic buzz and an `unseen` counter for the flashing banner. Browsers block
 * audio until a user gesture, so on web sound starts disabled until
 * `enableSound()` is called from a tap.
 */
export function useOrderAlert() {
  const player = useAudioPlayer(BEEP);
  const [unseen, setUnseen] = useState(0);
  const [soundOn, setSoundOn] = useState(SOUND_DEFAULT);
  // Read by callbacks fired from live events; only written in enableSound.
  const soundRef = useRef(SOUND_DEFAULT);

  useEffect(() => {
    setAudioModeAsync({ playsInSilentMode: true, interruptionMode: 'duckOthers' }).catch(() => {});
  }, []);

  const beep = useCallback(() => {
    if (!soundRef.current) return;
    try {
      player
        .seekTo(0)
        .catch(() => {})
        .finally(() => player.play());
    } catch {
      /* audio unavailable — banner + haptics still alert */
    }
  }, [player]);

  const trigger = useCallback(() => {
    setUnseen((n) => n + 1);
    beep();
    Haptics.notificationAsync(Haptics.NotificationFeedbackType.Warning).catch(() => {});
  }, [beep]);

  const acknowledge = useCallback(() => setUnseen(0), []);

  const enableSound = useCallback(() => {
    soundRef.current = true;
    setSoundOn(true);
    beep(); // played from the tap, which unlocks audio in the browser
  }, [beep]);

  useEffect(() => {
    if (unseen === 0) return;
    const t = setInterval(beep, REPEAT_MS);
    return () => clearInterval(t);
  }, [unseen, beep]);

  return { unseen, trigger, acknowledge, soundOn, enableSound };
}
