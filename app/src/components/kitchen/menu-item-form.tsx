import { useRef, useState } from 'react';

import { Button, Chips, ErrorText, Field } from '@/components/ui';
import { api, newKey } from '@/lib/api';
import { rupeesToPaise } from '@/lib/money';
import type { MenuItem, NewMenuItem } from '@/lib/types';
import { useAction } from '@/lib/use-fetch';

const DIETS = ['veg', 'non_veg'] as const;
type Diet = (typeof DIETS)[number];

/** Paise -> editable rupees string ("120" or "120.50"). */
function paiseToInput(p: number): string {
  return p % 100 === 0 ? String(p / 100) : (p / 100).toFixed(2);
}

/**
 * Owner form to add a menu item (POST, idempotent) or edit one (PATCH with
 * only the changed fields).
 */
export function MenuItemForm({
  initial,
  categories,
  onSaved,
}: {
  initial?: MenuItem;
  categories: string[];
  onSaved: (item: MenuItem) => void;
}) {
  const [name, setName] = useState(initial?.name ?? '');
  const [price, setPrice] = useState(initial ? paiseToInput(initial.pricePaise) : '');
  const [category, setCategory] = useState(initial?.category ?? categories[0] ?? '');
  const [diet, setDiet] = useState<Diet>(initial && !initial.veg ? 'non_veg' : 'veg');
  const [invalid, setInvalid] = useState<string | null>(null);
  const key = useRef(newKey());

  const save = useAction(async (draft: NewMenuItem) => {
    if (initial) {
      const patch: Partial<NewMenuItem> = {};
      (Object.keys(draft) as (keyof NewMenuItem)[]).forEach((k) => {
        if (draft[k] !== initial[k]) (patch as Record<string, unknown>)[k] = draft[k];
      });
      return Object.keys(patch).length ? api.patch<MenuItem>(`/api/menu/${initial.id}`, patch) : initial;
    }
    const created = await api.post<MenuItem>('/api/menu', draft, { idempotencyKey: key.current });
    key.current = newKey();
    return created;
  });

  const submit = async () => {
    const pricePaise = rupeesToPaise(price);
    const n = name.trim();
    const cat = category.trim();
    if (!n) return setInvalid('Enter a name.');
    if (!cat) return setInvalid('Enter a category.');
    if (!Number.isFinite(pricePaise) || pricePaise <= 0) return setInvalid('Enter a price in rupees, e.g. 120 or 99.50.');
    setInvalid(null);
    const saved = await save.run({
      name: n,
      category: cat,
      pricePaise,
      veg: diet === 'veg',
      available: initial?.available ?? true,
    });
    if (saved) onSaved(saved);
  };

  return (
    <>
      <Field label="Name" value={name} onChangeText={setName} placeholder="Masala Chai" autoFocus={!initial} />
      <Field
        label="Price (₹)"
        value={price}
        onChangeText={setPrice}
        keyboardType="decimal-pad"
        placeholder="120"
      />
      <Field label="Category" value={category} onChangeText={setCategory} placeholder="Beverages" />
      {categories.length > 0 && <Chips options={categories} value={category} onChange={setCategory} format={(c) => c} />}
      <Chips options={DIETS} value={diet} onChange={setDiet} format={(d) => (d === 'veg' ? 'Veg' : 'Non-veg')} />
      <ErrorText error={invalid ?? save.error} />
      <Button title={initial ? 'Save changes' : 'Add item'} onPress={() => void submit()} busy={save.busy} />
    </>
  );
}
