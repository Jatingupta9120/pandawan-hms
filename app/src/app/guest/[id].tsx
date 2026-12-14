// Guest detail: profile, edit, KYC ID image (view / retake), stay history.
import { Image } from 'expo-image';
import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';

import { cleanGuest, draftFrom, GuestForm, validateGuest, type GuestDraft } from '@/components/frontdesk/GuestForm';
import { kycImageSource, pickIdImage, uploadGuestKyc } from '@/components/frontdesk/kyc';
import { errorMessage } from '@/components/frontdesk/shared';
import { Badge, Body, Button, C, Card, Empty, ErrorText, H2, KV, label, Loading, Row, Screen, Title } from '@/components/ui';
import { api } from '@/lib/api';
import { formatTime } from '@/lib/dates';
import { formatINR } from '@/lib/money';
import type { Guest, GuestDetail } from '@/lib/types';
import { useFetch } from '@/lib/use-fetch';

export default function GuestScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { data: guest, error, loading, reload } = useFetch<GuestDetail>(`/api/guests/${Number(id)}`);
  const [editing, setEditing] = useState<GuestDraft | null>(null);
  const [imgVersion, setImgVersion] = useState(0);
  const [busy, setBusy] = useState<'save' | 'kyc' | null>(null);
  const [msg, setMsg] = useState<string | null>(null);

  if (!guest) return <Screen>{loading ? <Loading /> : <ErrorText error={error ?? 'Guest not found'} />}</Screen>;

  const save = async () => {
    if (!editing) return;
    const invalid = validateGuest(editing);
    if (invalid) return setMsg(invalid);
    setBusy('save');
    setMsg(null);
    try {
      await api.patch<Guest>(`/api/guests/${guest.id}`, cleanGuest(editing));
      setEditing(null);
      await reload();
    } catch (e) {
      setMsg(errorMessage(e));
    } finally {
      setBusy(null);
    }
  };

  const uploadId = async () => {
    setMsg(null);
    try {
      const img = await pickIdImage();
      if (!img) return;
      setBusy('kyc');
      await uploadGuestKyc(guest.id, img);
      setImgVersion((v) => v + 1);
      await reload();
    } catch (e) {
      setMsg(`ID upload failed: ${errorMessage(e)}`);
    } finally {
      setBusy(null);
    }
  };

  const stays = guest.stays ?? [];

  return (
    <Screen refreshing={loading} onRefresh={() => void reload()}>
      <Stack.Screen options={{ title: guest.name }} />
      <ErrorText error={msg} />
      {editing ? (
        <Card>
          <H2>Edit guest</H2>
          <GuestForm value={editing} onChange={setEditing} />
          <Row>
            <Button title="Save" onPress={() => void save()} busy={busy === 'save'} />
            <Button title="Cancel" variant="secondary" onPress={() => setEditing(null)} disabled={busy === 'save'} />
          </Row>
        </Card>
      ) : (
        <Card>
          <Row style={{ justifyContent: 'space-between' }}>
            <Title>{guest.name}</Title>
            {guest.hasIdImage ? <Badge text="ID verified" color={C.ok} /> : <Badge text="ID missing" color={C.warn} />}
          </Row>
          <KV k="Phone" v={guest.phone} />
          {guest.email ? <KV k="Email" v={guest.email} /> : null}
          {guest.address ? <KV k="Address" v={guest.address} /> : null}
          <KV k="ID" v={guest.idType ? `${label(guest.idType)} ${guest.idNumber}` : '—'} />
          {guest.gstin ? <KV k="GSTIN" v={guest.gstin} /> : null}
          <KV k="Guest since" v={formatTime(guest.createdAt)} />
          <Button title="Edit details" variant="secondary" onPress={() => setEditing(draftFrom(guest))} />
        </Card>
      )}

      <Card>
        <H2>ID document</H2>
        {guest.hasIdImage ? (
          <Image
            source={kycImageSource(guest.id, imgVersion)}
            cachePolicy="none"
            contentFit="contain"
            style={{ width: '100%', aspectRatio: 1.6, borderRadius: 8, backgroundColor: C.border }}
            accessibilityLabel="Guest ID image"
          />
        ) : (
          <Body muted>No ID image on file.</Body>
        )}
        <Button title={guest.hasIdImage ? 'Retake / replace ID' : 'Scan or upload ID'} onPress={() => void uploadId()} busy={busy === 'kyc'} />
      </Card>

      <H2>Stays ({stays.length})</H2>
      {stays.length === 0 ? (
        <Empty text="No stays yet" />
      ) : (
        stays.map((s) => (
          <Card key={s.id} onPress={() => router.push(`/stay/${s.id}`)}>
            <Row style={{ justifyContent: 'space-between' }}>
              <Body bold>Room {s.roomNumber}</Body>
              <Badge text={label(s.status)} color={s.status === 'active' ? C.info : C.muted} />
            </Row>
            <Body muted>
              {formatTime(s.checkedInAt)}
              {s.checkedOutAt ? ` → ${formatTime(s.checkedOutAt)}` : ' · in house'} · {formatINR(s.tariffPaise)}/night
            </Body>
          </Card>
        ))
      )}
    </Screen>
  );
}
