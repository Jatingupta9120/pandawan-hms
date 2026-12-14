import type { ReactNode } from 'react';
import { KeyboardAvoidingView, Modal, Platform, ScrollView, StyleSheet, View } from 'react-native';

import { Button, C, H2, Row } from '@/components/ui';

/** Centered modal panel with a title and Close button, used for forms. */
export function Sheet({
  visible,
  title,
  onClose,
  children,
}: {
  visible: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <Modal visible={visible} transparent animationType="fade" onRequestClose={onClose}>
      <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={styles.backdrop}>
        <View style={styles.panel}>
          <Row style={{ justifyContent: 'space-between' }}>
            <H2>{title}</H2>
            <Button small variant="secondary" title="Close" onPress={onClose} />
          </Row>
          <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ gap: 12, paddingVertical: 8 }}>
            {children}
          </ScrollView>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.45)', justifyContent: 'center', padding: 16 },
  panel: {
    backgroundColor: C.bg,
    borderRadius: 16,
    padding: 16,
    gap: 8,
    width: '100%',
    maxWidth: 560,
    maxHeight: '90%',
    alignSelf: 'center',
  },
});
