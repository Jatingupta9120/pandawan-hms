// Owner › QR codes and booking widget link.
import * as WebBrowser from 'expo-web-browser';
import { Text } from 'react-native';

import { useRefreshTick } from '@/components/billing/use-refresh';
import { Badge, Body, Button, C, Card, Empty, ErrorText, H2, Loading, Row, label } from '@/components/ui';
import { api } from '@/lib/api';
import type { QrCode } from '@/lib/types';
import { useAction, useFetch } from '@/lib/use-fetch';

const mono = { fontFamily: 'monospace', fontSize: 13, color: C.text } as const;

export function QrCodes({ refreshTick }: { refreshTick: number }) {
  const list = useFetch<QrCode[]>('/api/qr');
  useRefreshTick(refreshTick, list.reload);
  const open = useAction(async () => {
    await WebBrowser.openBrowserAsync(api.url('/api/qr/sheet', true));
  });
  const bookUrl = api.url('/book');
  const embed = `<iframe src="${bookUrl}" width="100%" height="720" style="border:0" title="Book Pandawan Resort"></iframe>`;
  return (
    <>
      <Card>
        <H2>Booking widget link</H2>
        <Body muted>Put this link on the website or social profiles. Long-press to copy.</Body>
        <Text selectable style={mono}>
          {bookUrl}
        </Text>
        <Body muted>Embed on your website:</Body>
        <Text selectable style={[mono, { backgroundColor: C.bg, padding: 8, borderRadius: 8 }]}>
          {embed}
        </Text>
      </Card>
      <Button title="Open printable QR sheet" onPress={() => void open.run()} busy={open.busy} />
      <ErrorText error={open.error} />
      <ErrorText error={list.error} />
      {!list.data && !list.error ? <Loading /> : null}
      {list.data && list.data.length === 0 ? <Empty text="No QR codes." /> : null}
      {list.data?.map((q) => (
        <Card key={q.token}>
          <Row style={{ justifyContent: 'space-between' }}>
            <Body bold>{q.label}</Body>
            <Badge text={label(q.kind)} color={q.kind === 'room' ? C.info : C.ok} />
          </Row>
          <Text selectable style={mono}>
            {q.url}
          </Text>
        </Card>
      ))}
    </>
  );
}
