// Live updates over Server-Sent Events, implemented with XMLHttpRequest so it
// works on web, iOS and Android (React Native has no EventSource).
// Events are not replayed: on (re)connect we call onEvent with a synthetic
// {type:'reconnect'} so screens re-fetch their lists.
import { useEffect, useLayoutEffect, useRef } from 'react';

import { api, apiConfig } from './api';
import type { LiveEvent, LiveTopic } from './types';

export function useLive(topics: LiveTopic[], onEvent: (e: LiveEvent) => void) {
  const handler = useRef(onEvent);
  useLayoutEffect(() => {
    handler.current = onEvent;
  });
  const key = topics.join(',');

  useEffect(() => {
    let xhr: XMLHttpRequest | null = null;
    let stopped = false;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let backoff = 1000;

    const connect = () => {
      if (stopped || !apiConfig.token) return;
      let seen = 0;
      let buf = '';
      xhr = new XMLHttpRequest();
      xhr.open('GET', api.url(`/api/live?topics=${key}`, true));
      xhr.setRequestHeader('Accept', 'text/event-stream');
      xhr.onprogress = () => {
        if (!xhr) return;
        backoff = 1000;
        buf += xhr.responseText.slice(seen);
        seen = xhr.responseText.length;
        let i: number;
        while ((i = buf.indexOf('\n\n')) >= 0) {
          const chunk = buf.slice(0, i);
          buf = buf.slice(i + 2);
          for (const line of chunk.split('\n')) {
            if (line.startsWith('data: ')) {
              try {
                handler.current(JSON.parse(line.slice(6)) as LiveEvent);
              } catch {
                /* ignore malformed */
              }
            }
          }
        }
      };
      xhr.onreadystatechange = () => {
        if (xhr?.readyState === 2) handler.current({ topic: topics[0], type: 'reconnect', data: null });
        if (xhr?.readyState === 4 && !stopped) {
          retry = setTimeout(connect, backoff);
          backoff = Math.min(backoff * 2, 15000);
        }
      };
      xhr.send();
    };
    connect();
    return () => {
      stopped = true;
      clearTimeout(retry);
      xhr?.abort();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
}
