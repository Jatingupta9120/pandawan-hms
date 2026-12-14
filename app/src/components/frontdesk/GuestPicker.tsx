// Step "who is the guest": search by name/phone, pick, or create a new guest with ID scan.
// Used by check-in and new reservation.
import { Image } from 'expo-image';
import { useEffect, useRef, useState } from 'react';
import { Text, View } from 'react-native';

import { Badge, Body, Button, C, Card, ErrorText, Field, H2, label, Row } from '@/components/ui';
import { api, newKey, qs } from '@/lib/api';
import type { Guest } from '@/lib/types';

import { cleanGuest, draftFrom, EMPTY_GUEST, GuestForm, validateGuest, type GuestDraft } from './GuestForm';
import { ocrIdImage, pickIdImage, uploadGuestKyc, type PickedImage } from './kyc';
import { errorMessage } from './shared';

type Props = { value: Guest | null; onChange: (g: Guest | null) => void };

export function GuestPicker({ value, onChange }: Props) {
  const [mode, setMode] = useState<'search' | 'new'>('search');
  const [query, setQuery] = useState('');

  if (value) return <SelectedGuest guest={value} onChange={onChange} />;

  if (mode === 'new') {
    const digits = query.replace(/\D/g, '');
    const initial = digits.length >= 6 ? { phone: query.trim() } : { name: query.trim() };
    return <NewGuest initial={initial} onCancel={() => setMode('search')} onCreated={onChange} />;
  }

  return (
    <View style={{ gap: 10 }}>
      <GuestSearch query={query} onQuery={setQuery} onPick={onChange} />
      <Button title="+ New guest" variant="secondary" onPress={() => setMode('new')} />
    </View>
  );
}

/** Debounced search list. */
export function GuestSearch({ query, onQuery, onPick }: { query: string; onQuery: (q: string) => void; onPick: (g: Guest) => void }) {
  const [results, setResults] = useState<Guest[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    const q = query.trim();
    if (q.length < 2) return;
    let live = true;
    const t = setTimeout(() => {
      setLoading(true);
      api
        .get<Guest[]>(`/api/guests${qs({ q })}`)
        .then((r) => live && (setResults(r ?? []), setError(null)))
        .catch((e) => live && setError(errorMessage(e)))
        .finally(() => live && setLoading(false));
    }, 300);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [query]);

  const searching = query.trim().length >= 2;
  const shown = searching ? results : [];

  return (
    <View style={{ gap: 8 }}>
      <Field label="Search guest by phone or name" value={query} onChangeText={onQuery} placeholder="e.g. 98765 or Sharma" autoCorrect={false} />
      <ErrorText error={error} />
      {searching && loading && <Body muted>Searching…</Body>}
      {searching && !loading && shown.length === 0 && !error && <Body muted>No guest found — add a new guest.</Body>}
      {shown.map((g) => (
        <GuestRow key={g.id} guest={g} onPress={() => onPick(g)} />
      ))}
    </View>
  );
}

export function GuestRow({ guest, onPress }: { guest: Guest; onPress: () => void }) {
  return (
    <Card onPress={onPress}>
      <Row style={{ justifyContent: 'space-between' }}>
        <View style={{ flex: 1 }}>
          <Body bold>{guest.name}</Body>
          <Body muted>{guest.phone}</Body>
        </View>
        <Row>
          {guest.idType ? <Badge text={label(guest.idType)} color={C.info} /> : null}
          {guest.hasIdImage ? <Badge text="ID verified" color={C.ok} /> : <Badge text="No ID" color={C.warn} />}
        </Row>
      </Row>
    </Card>
  );
}

function SelectedGuest({ guest, onChange }: { guest: Guest; onChange: (g: Guest | null) => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const scan = async () => {
    setError(null);
    try {
      const img = await pickIdImage();
      if (!img) return;
      setBusy(true);
      onChange(await uploadGuestKyc(guest.id, img));
    } catch (e) {
      setError(`ID upload failed: ${errorMessage(e)}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card>
      <Row style={{ justifyContent: 'space-between' }}>
        <View style={{ flex: 1 }}>
          <H2>{guest.name}</H2>
          <Body muted>{guest.phone}</Body>
          {guest.idType ? <Body muted>{`${label(guest.idType)} ${guest.idNumber}`}</Body> : null}
        </View>
        {guest.hasIdImage ? <Badge text="ID verified" color={C.ok} /> : <Badge text="ID missing" color={C.warn} />}
      </Row>
      <ErrorText error={error} />
      <Row style={{ flexWrap: 'wrap' }}>
        {!guest.hasIdImage && <Button small title="Scan ID" onPress={() => void scan()} busy={busy} />}
        <Button small variant="secondary" title="Change guest" onPress={() => onChange(null)} disabled={busy} />
      </Row>
    </Card>
  );
}

function NewGuest({ initial, onCancel, onCreated }: { initial: Partial<GuestDraft>; onCancel: () => void; onCreated: (g: Guest) => void }) {
  const [draft, setDraft] = useState<GuestDraft>(() => draftFrom({ ...EMPTY_GUEST, ...initial }));
  const [image, setImage] = useState<PickedImage | null>(null);
  const [scanning, setScanning] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const key = useRef(newKey());
  // Once the guest exists, a retry only re-attempts the ID upload.
  const [created, setCreated] = useState<Guest | null>(null);

  const scan = async () => {
    setError(null);
    setNote(null);
    try {
      const img = await pickIdImage();
      if (!img) return;
      setImage(img);
      setScanning(true);
      const ocr = await ocrIdImage(img);
      const filled = {
        name: draft.name || ocr.name,
        idType: draft.idType || ocr.idType,
        idNumber: draft.idNumber || ocr.idNumber,
        address: draft.address || ocr.address,
      };
      setDraft({ ...draft, ...filled });
      const got = [ocr.name, ocr.idType, ocr.idNumber, ocr.address].some(Boolean);
      setNote(got ? 'Details read from ID — please check them.' : 'Could not read the ID — please type the details.');
    } catch (e) {
      setNote(`Could not read the ID (${errorMessage(e)}) — please type the details.`);
    } finally {
      setScanning(false);
    }
  };

  const save = async () => {
    const invalid = validateGuest(draft);
    if (invalid) return setError(invalid);
    setSaving(true);
    setError(null);
    let guest = created;
    try {
      guest ??= await api.post<Guest>('/api/guests', cleanGuest(draft), { idempotencyKey: key.current });
      setCreated(guest);
      if (image) guest = await uploadGuestKyc(guest.id, image);
      key.current = newKey();
      onCreated(guest);
    } catch (e) {
      setError(guest ? `Guest saved, but ID upload failed: ${errorMessage(e)}` : errorMessage(e));
    } finally {
      setSaving(false);
    }
  };

  const skipUpload = () => {
    if (!created) return;
    key.current = newKey();
    onCreated(created);
  };

  return (
    <Card>
      <H2>New guest</H2>
      <Row style={{ flexWrap: 'wrap' }}>
        <Button title={image ? 'Retake ID photo' : 'Scan ID'} onPress={() => void scan()} busy={scanning} disabled={saving} />
        {image && <Image source={{ uri: image.uri }} style={{ width: 96, height: 64, borderRadius: 6 }} contentFit="cover" />}
      </Row>
      {note && <Text style={{ color: C.muted }}>{note}</Text>}
      <GuestForm value={draft} onChange={setDraft} />
      <ErrorText error={error} />
      <Row style={{ flexWrap: 'wrap' }}>
        <Button title="Save guest" onPress={() => void save()} busy={saving} disabled={scanning} />
        {created && !saving ? (
          <Button title="Continue without ID" variant="secondary" onPress={skipUpload} />
        ) : (
          <Button title="Back to search" variant="secondary" onPress={onCancel} disabled={saving} />
        )}
      </Row>
    </Card>
  );
}
