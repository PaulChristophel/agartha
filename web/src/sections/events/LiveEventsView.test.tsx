import '@testing-library/jest-dom/vitest';
import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, screen, render, cleanup, waitFor } from '@testing-library/react';

import { MAX_EVENTS, mergeEvents } from 'src/hooks/saltEvent/useLiveEvents.ts';

import { apiClient } from 'src/api/client.ts';

import LiveEventsView from './LiveEventsView.tsx';

class FakeSource {
  static readonly CLOSED = 2;
  static all: FakeSource[] = [];
  readyState = 1;
  onopen?: () => void;
  onerror?: () => void;
  private listener?: (message: { data: string }) => void;
  constructor(readonly url: string) {
    FakeSource.all.push(this);
  }
  addEventListener(_name: string, listener: (message: { data: string }) => void) {
    this.listener = listener;
  }
  close() {
    this.readyState = 2;
  }
  send(ids: number[], skipped = false) {
    act(() => this.listener?.({ data: JSON.stringify({ events: ids.map(event), skipped }) }));
  }
}

const event = (id: number) => ({
  id,
  tag: `salt/tag/${id}`,
  master_id: 'master',
  alter_time: '2026-12-23T10:00:00Z',
});
const latest = () => FakeSource.all[FakeSource.all.length - 1];

const open = (search = '') => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[`/events/live${search}`]}>
        <LiveEventsView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  act(() => latest().onopen?.());
};

describe('LiveEventsView', () => {
  beforeEach(() => {
    FakeSource.all = [];
    vi.stubGlobal('EventSource', FakeSource);
  });
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('shows events as they arrive, and holds them back while it is paused', async () => {
    open();
    expect(screen.getByRole('status')).toHaveTextContent('Live');
    latest().send([1]);
    expect(screen.getByText('salt/tag/1')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Pause' }));
    latest().send([1, 2, 3]);
    expect(screen.queryByText('salt/tag/2')).not.toBeInTheDocument();
    expect(screen.getByText('2 new')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Resume' }));
    expect(screen.getAllByText(/^salt\/tag/).map((cell) => cell.textContent)).toEqual([
      'salt/tag/3',
      'salt/tag/2',
      'salt/tag/1',
    ]);
  });

  it('starts over with another filter', async () => {
    open('?tag=salt/job');
    const first = latest();
    expect(first.url).toBe('/api/v1/salt_event/stream?tag=salt%2Fjob*');
    first.send([1], true);
    expect(screen.getByText(/some are missing/)).toBeInTheDocument();
    await userEvent.type(screen.getByRole('textbox', { name: 'Master ID' }), 'm1');
    await waitFor(() => expect(latest().url).toContain('master_id=m1'));
    expect(first.readyState).toBe(2);
    expect(screen.queryByText('salt/tag/1')).not.toBeInTheDocument();
    expect(screen.queryByText(/some are missing/)).not.toBeInTheDocument();
  });

  it('connects again when the server refuses, after a request that notices a lost session', async () => {
    vi.useFakeTimers();
    const get = vi.spyOn(apiClient, 'get').mockRejectedValue(new Error('Bad gateway'));
    open();
    // The browser retries by itself.
    latest().readyState = 0;
    act(() => latest().onerror?.());
    expect(screen.getByRole('status')).toHaveTextContent('Connecting…');
    expect(get).not.toHaveBeenCalled();
    latest().close();
    act(() => latest().onerror?.());
    expect(get).toHaveBeenCalledTimes(1);
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(FakeSource.all).toHaveLength(2);
  });

  it('keeps only the newest events', () => {
    const many = Array.from({ length: MAX_EVENTS + 5 }, (_, id) => event(id));
    const kept = mergeEvents(many.slice(0, 10), many);
    expect(kept).toHaveLength(MAX_EVENTS);
    expect(kept[0].id).toBe(MAX_EVENTS + 4);
  });
});
