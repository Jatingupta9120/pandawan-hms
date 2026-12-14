// Menu: availability toggles for the kitchen; owner can also edit and add items.
import { useMemo, useState } from 'react';
import { RefreshControl, SectionList, StyleSheet, Switch, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { MenuItemForm } from '@/components/kitchen/menu-item-form';
import { Sheet } from '@/components/kitchen/sheet';
import { Toast, useToast } from '@/components/kitchen/toast';
import { usePullRefresh } from '@/components/kitchen/use-now';
import { Button, C, Empty, ErrorText, Loading } from '@/components/ui';
import { api, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { formatINR } from '@/lib/money';
import type { MenuItem } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

type Editing = MenuItem | 'new' | null;

export default function MenuScreen() {
  const { can } = useAuth();
  const canToggle = can('kitchen');
  const isOwner = can(); // no roles = owner only

  const { data, error, loading, reload, setData } = useFetch<MenuItem[]>('/api/menu');
  const pull = usePullRefresh(reload);
  const toast = useToast();
  const [editing, setEditing] = useState<Editing>(null);
  const [toggling, setToggling] = useState<ReadonlySet<number>>(() => new Set());

  const sections = useMemo(() => {
    const by = new Map<string, MenuItem[]>();
    for (const m of data ?? []) by.set(m.category, [...(by.get(m.category) ?? []), m]);
    return [...by.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([title, items]) => ({ title, data: items.sort((a, b) => a.name.localeCompare(b.name)) }));
  }, [data]);
  const categories = useMemo(() => sections.map((s) => s.title), [sections]);

  const replace = (item: MenuItem) =>
    setData((list) => (list?.some((m) => m.id === item.id) ? list.map((m) => (m.id === item.id ? item : m)) : [...(list ?? []), item]));

  const setBusy = (id: number, on: boolean) =>
    setToggling((s) => {
      const n = new Set(s);
      if (on) n.add(id);
      else n.delete(id);
      return n;
    });

  const toggle = async (item: MenuItem, available: boolean) => {
    setBusy(item.id, true);
    replace({ ...item, available }); // optimistic
    try {
      replace(await api.patch<MenuItem>(`/api/menu/${item.id}`, { available }));
    } catch (e) {
      replace(item);
      toast.show(`Could not update ${item.name}: ${e instanceof ApiError ? e.message : String(e)}`);
    } finally {
      setBusy(item.id, false);
    }
  };

  const onSaved = (item: MenuItem) => {
    replace(item);
    toast.show(editing === 'new' ? `Added ${item.name}` : `Saved ${item.name}`);
    setEditing(null);
  };

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: C.bg }} edges={['bottom']}>
      <SectionList
        sections={sections}
        keyExtractor={(m) => String(m.id)}
        contentContainerStyle={styles.list}
        stickySectionHeadersEnabled
        refreshControl={<RefreshControl refreshing={pull.refreshing} onRefresh={pull.onRefresh} />}
        ListHeaderComponent={
          <View style={{ gap: 12, marginBottom: 4 }}>
            <ErrorText error={error} />
            {isOwner && <Button title="+ Add item" onPress={() => setEditing('new')} />}
          </View>
        }
        ListEmptyComponent={!data && loading ? <Loading /> : <Empty text="No menu items yet." />}
        renderSectionHeader={({ section }) => (
          <Text style={styles.section}>
            {section.title} <Text style={styles.count}>({section.data.length})</Text>
          </Text>
        )}
        renderItem={({ item }) => (
          <View style={[styles.row, !item.available && { opacity: 0.6 }]}>
            <VegMark veg={item.veg} />
            <View style={{ flex: 1 }}>
              <Text style={styles.name}>{item.name}</Text>
              <Text style={styles.price}>
                {formatINR(item.pricePaise)}
                {!item.available && <Text style={{ color: C.danger }}> · Unavailable</Text>}
              </Text>
            </View>
            {isOwner && <Button small variant="secondary" title="Edit" onPress={() => setEditing(item)} />}
            <Switch
              value={item.available}
              disabled={!canToggle || toggling.has(item.id)}
              onValueChange={(v) => void toggle(item, v)}
              trackColor={{ true: C.ok, false: C.border }}
              accessibilityLabel={`${item.name} available`}
            />
          </View>
        )}
      />
      <Sheet
        visible={editing !== null}
        title={editing === 'new' ? 'Add menu item' : 'Edit menu item'}
        onClose={() => setEditing(null)}>
        {editing !== null && (
          <MenuItemForm
            key={editing === 'new' ? 'new' : editing.id}
            initial={editing === 'new' ? undefined : editing}
            categories={categories}
            onSaved={onSaved}
          />
        )}
      </Sheet>
      <Toast text={toast.text} onPress={toast.hide} />
    </SafeAreaView>
  );
}

/** Indian veg / non-veg symbol: coloured dot in a square. */
function VegMark({ veg }: { veg: boolean }) {
  const color = veg ? '#12B76A' : '#B42318';
  return (
    <View style={[styles.mark, { borderColor: color }]} accessibilityLabel={veg ? 'Veg' : 'Non-veg'}>
      <View style={[styles.markDot, { backgroundColor: color }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  list: { padding: 16, paddingBottom: 96, gap: 8 },
  section: { fontSize: 18, fontWeight: '800', color: C.text, backgroundColor: C.bg, paddingTop: 12, paddingBottom: 6 },
  count: { fontSize: 14, fontWeight: '600', color: C.muted },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    backgroundColor: C.card,
    borderWidth: 1,
    borderColor: C.border,
    borderRadius: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  name: { fontSize: 17, fontWeight: '700', color: C.text },
  price: { fontSize: 15, color: C.muted, marginTop: 2 },
  mark: { width: 18, height: 18, borderWidth: 2, borderRadius: 3, alignItems: 'center', justifyContent: 'center' },
  markDot: { width: 8, height: 8, borderRadius: 4 },
});
