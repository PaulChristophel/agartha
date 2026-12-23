import { AxiosError } from 'axios';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { ApiError } from 'src/api/client.ts';

import EventDetailsView from './EventDetailsView.tsx';
import ReturnDetailsView from '../returnDetails/ReturnDetailsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', async (load) => ({
  ...(await load<object>()),
  apiClient: { get: mocks.get },
}));

const apiError = (status: number) =>
  new ApiError(
    new AxiosError('Database error', undefined, undefined, undefined, {
      status,
    } as never)
  );

const show = (path: string) =>
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/event/:id" element={<EventDetailsView />} />
          <Route path="/return/:jid/:id" element={<ReturnDetailsView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );

beforeEach(() => {
  mocks.get.mockReset();
});

describe('EventDetailsView', () => {
  it('links to the return and the minion of the event', async () => {
    mocks.get.mockResolvedValue({
      data: {
        id: 7,
        tag: 'salt/job/2026/ret/web1',
        master_id: 'master1',
        alter_time: '2026-12-19T17:20:41Z',
        data: { cmd: '_return' },
      },
    });
    show('/event/7');
    expect(await screen.findByRole('link', { name: 'salt/job/2026/ret/web1' })).toHaveAttribute(
      'href',
      '/return/2026/web1/'
    );
    expect(screen.getByRole('link', { name: 'web1' })).toHaveAttribute('href', '/minion/web1/');
    expect(screen.getByText('master1')).toBeVisible();
  });

  it('explains IDs that are not valid without asking for them', () => {
    show('/event/abc');
    expect(screen.getByText('“abc” is not an event ID.')).toBeVisible();
    expect(mocks.get).not.toHaveBeenCalled();
  });

  it('explains missing events', async () => {
    mocks.get.mockRejectedValue(apiError(404));
    show('/event/7');
    expect(await screen.findByText(/Event 7 is not on record/)).toBeVisible();
  });
});

describe('ReturnDetailsView', () => {
  it('names the status like the list of returns', async () => {
    mocks.get.mockResolvedValue({
      data: { id: 'web1', jid: '2026', fun: 'test.ping', success: false, full_ret: {} },
    });
    show('/return/2026/web1');
    expect(await screen.findByText('Failed')).toBeVisible();
    expect(screen.getByRole('link', { name: 'test.ping' })).toHaveAttribute(
      'href',
      '/returns/?fun=test.ping'
    );
  });

  it('tells a missing return from an error', async () => {
    mocks.get.mockRejectedValue(apiError(404));
    const { unmount } = show('/return/2026/web1');
    expect(await screen.findByText(/may not have answered yet/)).toBeVisible();
    unmount();
    mocks.get.mockRejectedValue(apiError(500));
    show('/return/2026/web1');
    expect(await screen.findByText('Database error')).toBeVisible();
  });
});
