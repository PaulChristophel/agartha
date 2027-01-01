import { MemoryRouter } from 'react-router-dom';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import RecentJobs from './RecentJobs.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', async (load) => ({
  ...(await load<object>()),
  apiClient: { get: mocks.get },
}));

const page = (results: object[]) => ({
  data: { results, paging: { num_pages: 1, count: results.length } },
});
const show = () =>
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <MemoryRouter>
        <RecentJobs minion="web1" />
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('RecentJobs', () => {
  beforeEach(() => {
    mocks.get.mockReset();
  });

  it('links to each return and to the Returns page', async () => {
    mocks.get.mockResolvedValue(
      page([
        {
          id: 'web1',
          jid: '2',
          fun: 'cmd.run',
          success: false,
          alter_time: '2026-01-05T10:00:00Z',
        },
        {
          id: 'web1',
          jid: '1',
          fun: 'test.ping',
          success: true,
          alter_time: '2026-01-04T10:00:00Z',
        },
      ])
    );
    show();
    expect(await screen.findByRole('link', { name: 'cmd.run' })).toHaveAttribute(
      'href',
      '/return/2/web1/'
    );
    expect(screen.getByRole('row', { name: /cmd.run Failed .*05 Jan 2026/ })).toBeInTheDocument();
    expect(
      screen.getByRole('row', { name: /test.ping Succeeded .*04 Jan 2026/ })
    ).toBeInTheDocument();
    expect(screen.getByText(/last 7 days/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Returns page/ })).toHaveAttribute(
      'href',
      '/returns/?minion=web1'
    );
    // The whole ID, so that the jobs of web10 stay out.
    expect(mocks.get.mock.calls[0][1].params).toMatchObject({ id: 'web1', since: undefined });
  });

  it('names every function of a combined command', async () => {
    mocks.get.mockResolvedValue(
      page([{ id: 'web1', jid: '3', fun: '{state.sls,cmd.run}', success: true, alter_time: '' }])
    );
    show();
    expect(await screen.findByRole('link', { name: 'state.sls, cmd.run' })).toBeInTheDocument();
  });

  it('says so when there are none', async () => {
    mocks.get.mockResolvedValue(page([]));
    show();
    expect(await screen.findByText('No jobs in the last 7 days.')).toBeInTheDocument();
  });

  it('shows why they did not load', async () => {
    mocks.get.mockRejectedValue(new Error('Database error'));
    show();
    expect(await screen.findByText('Database error')).toBeInTheDocument();
  });
});
