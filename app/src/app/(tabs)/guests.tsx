// Guest CRM list: search by name/phone, tap for details.
import { router } from 'expo-router';
import { useEffect, useState } from 'react';

import { GuestRow } from '@/components/frontdesk/GuestPicker';
import { Empty, ErrorText, Field, Loading, Screen } from '@/components/ui';
import { qs } from '@/lib/api';
import type { Guest } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

export default function GuestsScreen() {
  const [query, setQuery] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => {
    const t = setTimeout(() => setQ(query.trim()), 300);
    return () => clearTimeout(t);
  }, [query]);
  const { data, error, loading, reload } = useFetch<Guest[]>(`/api/guests${qs({ q })}`);

  return (
    <Screen refreshing={loading && !!data} onRefresh={() => void reload()}>
      <Field label="Search by name or phone" value={query} onChangeText={setQuery} placeholder="e.g. 98765 or Sharma" autoCorrect={false} />
      <ErrorText error={error} />
      {!data && loading ? (
        <Loading />
      ) : (data ?? []).length === 0 ? (
        <Empty text={q ? 'No guests match' : 'No guests yet'} />
      ) : (
        (data ?? []).map((g) => <GuestRow key={g.id} guest={g} onPress={() => router.push(`/guest/${g.id}`)} />)
      )}
    </Screen>
  );
}
