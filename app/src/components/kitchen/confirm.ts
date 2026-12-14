import { Alert, Platform } from 'react-native';

/** Cross-platform yes/no confirm (RN Alert buttons are a no-op on web). */
export function confirmAsync(title: string, message: string, okText = 'Yes'): Promise<boolean> {
  if (Platform.OS === 'web') {
    const c = (globalThis as { confirm?: (m: string) => boolean }).confirm;
    return Promise.resolve(c ? c(`${title}\n\n${message}`) : true);
  }
  return new Promise((resolve) =>
    Alert.alert(
      title,
      message,
      [
        { text: 'No', style: 'cancel', onPress: () => resolve(false) },
        { text: okText, style: 'destructive', onPress: () => resolve(true) },
      ],
      { cancelable: true, onDismiss: () => resolve(false) },
    ),
  );
}
