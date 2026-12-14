import { useEffect, useState } from 'react';
import { Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { Body, Button, C, Card, Chips, ErrorText, Field, Title } from '@/components/ui';
import { api, apiConfig, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import type { Staff } from '@/lib/types';

export default function Login() {
  const { login, setServerUrl } = useAuth();
  const [staff, setStaff] = useState<Staff[]>([]);
  const [who, setWho] = useState<string>();
  const [pin, setPin] = useState('');
  const [url, setUrl] = useState(apiConfig.baseUrl);
  const [showServer, setShowServer] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const loadStaff = async () => {
    try {
      setStaff(await api.get<Staff[]>('/api/auth/staff'));
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
      setShowServer(true);
    }
  };
  useEffect(() => {
    // Initial load: setState only inside promise callbacks.
    api
      .get<Staff[]>('/api/auth/staff')
      .then(setStaff)
      .catch((e: unknown) => {
        setError(e instanceof ApiError ? e.message : String(e));
        setShowServer(true);
      });
  }, []);

  const byName = new Map(staff.map((s) => [s.name, s]));
  const submit = async () => {
    const s = who ? byName.get(who) : undefined;
    if (!s) return setError('Select your name');
    setBusy(true);
    setError(null);
    try {
      await login(s.id, pin);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
      setPin('');
    } finally {
      setBusy(false);
    }
  };

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: C.bg, justifyContent: 'center', padding: 20 }}>
      <View style={{ maxWidth: 460, width: '100%', alignSelf: 'center', gap: 16 }}>
        <View style={{ alignItems: 'center', gap: 4 }}>
          <Text style={{ fontSize: 28, fontWeight: '800', color: C.primary }}>The Pandawan Resort</Text>
          <Body muted>Staff login</Body>
        </View>
        <Card style={{ gap: 14 }}>
          <Title>Who are you?</Title>
          <Chips options={staff.map((s) => s.name)} value={who} onChange={setWho} format={(n) => n} />
          <Field
            label="PIN"
            value={pin}
            onChangeText={setPin}
            keyboardType="number-pad"
            secureTextEntry
            maxLength={6}
            onSubmitEditing={submit}
          />
          <ErrorText error={error} />
          <Button title="Log in" onPress={submit} busy={busy} disabled={!who || pin.length < 4} />
        </Card>
        {showServer ? (
          <Card style={{ gap: 10 }}>
            <Field label="Server address" value={url} onChangeText={setUrl} autoCapitalize="none" keyboardType="url" />
            <Button
              title="Save & retry"
              variant="secondary"
              onPress={async () => {
                await setServerUrl(url);
                await loadStaff();
              }}
            />
          </Card>
        ) : (
          <Text style={{ color: C.muted, textAlign: 'center' }} onPress={() => setShowServer(true)}>
            Server: {apiConfig.baseUrl} (change)
          </Text>
        )}
      </View>
    </SafeAreaView>
  );
}
