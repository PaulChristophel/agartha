import { useState, useEffect } from 'react';

import { apiClient } from 'src/api/client.ts';

/** An event without its data. */
export interface LiveEvent {
  id: number;
  tag: string;
  master_id: string;
  alter_time: string;
}

interface Batch {
  events: LiveEvent[];
  skipped: boolean;
}

export const MAX_EVENTS = 200;
const URL = '/api/v1/salt_event';
const RETRY_MS = 5_000;

/** The newest events first. Those that the server sends twice show up once. */
export function mergeEvents(known: LiveEvent[], added: LiveEvent[]): LiveEvent[] {
  const byId = new Map(known.map((event) => [event.id, event]));
  added.forEach((event) => {
    if (!byId.has(event.id)) byId.set(event.id, event);
  });
  return [...byId.values()].sort((a, b) => b.id - a.id).slice(0, MAX_EVENTS);
}

/** Follows events from now on. Other filters start over. */
export default function useLiveEvents(tag: string, masterID: string) {
  const [events, setEvents] = useState<LiveEvent[]>([]);
  const [isConnected, setIsConnected] = useState(false);
  /** Whether the server had to leave events out. */
  const [skipped, setSkipped] = useState(false);

  useEffect(() => {
    let source: EventSource | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let ended = false;
    setEvents([]);
    setSkipped(false);
    setIsConnected(false);

    const params = new URLSearchParams();
    if (tag) params.set('tag', `${tag}*`);
    if (masterID) params.set('master_id', masterID);

    const connect = () => {
      source = new EventSource(`${URL}/stream?${params}`);
      source.onopen = () => setIsConnected(true);
      source.addEventListener('events', ({ data }: MessageEvent<string>) => {
        const batch = JSON.parse(data) as Batch;
        if (batch.skipped) setSkipped(true);
        setEvents((known) => mergeEvents(known, batch.events));
      });
      source.onerror = () => {
        setIsConnected(false);
        // The browser connects again by itself, unless the server answered with an error.
        if (source?.readyState !== EventSource.CLOSED) return;
        const again = () => {
          if (!ended) retry = setTimeout(connect, RETRY_MS);
        };
        // The browser doesn't tell the error. If the session is over, this request signs out.
        apiClient.get(URL, { params: { per_page: 1 } }).then(again, again);
      };
    };
    connect();
    return () => {
      ended = true;
      clearTimeout(retry);
      source?.close();
    };
  }, [tag, masterID]);

  return { events, isConnected, skipped };
}
