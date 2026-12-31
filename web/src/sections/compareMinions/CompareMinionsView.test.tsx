import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import CompareMinionsView from './CompareMinionsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get },
  isApiError: (error: { status?: number } | null) => error?.status !== undefined,
}));

const answers: Record<string, unknown> = {
  '/api/v1/salt_minion/web1': {
    grains: { id: 'web1', os: 'Debian', osrelease: '12' },
    pillar: { role: 'web' },
  },
  '/api/v1/salt_minion/web2': {
    grains: { id: 'web2', os: 'Debian', osrelease: '13' },
    pillar: { role: 'web' },
  },
  '/api/v1/salt_minion/db1': { grains: { id: 'db1' }, pillar: null, pillar_hidden: true },
  '/api/v1/high_state/web1': {
    alter_time: '2026-12-22T12:00:00Z',
    return: { 'pkg_|-nginx_|-nginx_|-installed': { result: true } },
  },
};

const show = (path: string) => {
  const router = createMemoryRouter(
    [{ path: '/compare-minions', element: <CompareMinionsView /> }],
    { initialEntries: [path] }
  );
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
  return router;
};

const paths = async () => {
  const table = await screen.findByRole('table');
  return within(table)
    .getAllByRole('row')
    .slice(1)
    .map((row) => within(row).getAllByRole('cell')[0].textContent);
};

describe('CompareMinionsView', () => {
  beforeEach(() => {
    mocks.get.mockReset().mockImplementation((url: string) => {
      if (url === '/api/v1/salt_minion') {
        return Promise.resolve({ data: { results: [], paging: { num_pages: 0, count: 0 } } });
      }
      return answers[url]
        ? Promise.resolve({ data: answers[url] })
        : Promise.reject(Object.assign(new Error('Not found'), { status: 404 }));
    });
  });

  it('shows the grains that differ, and names and addresses only when asked', async () => {
    show('/compare-minions?a=web1&b=web2');
    expect(await paths()).toEqual(['osrelease']);
    await userEvent.click(screen.getByRole('button', { name: 'Show them' }));
    expect(await paths()).toEqual(['id', 'osrelease']);
    await userEvent.click(screen.getByRole('checkbox', { name: 'Show what is the same too' }));
    expect(await paths()).toEqual(['id', 'os', 'osrelease']);
  });

  it('explains pillar that Salt hides, and still compares the grains', async () => {
    show('/compare-minions?a=web1&b=db1&tab=pillar');
    expect(await screen.findByText(/doesn’t let you read that of db1\./)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('tab', { name: 'Grains' }));
    expect(await screen.findByRole('table')).toBeInTheDocument();
  });

  it('says so when nothing differs', async () => {
    show('/compare-minions?a=web1&b=web2&tab=pillar');
    expect(await screen.findByText('No differences.')).toBeInTheDocument();
    expect(screen.getByText('0 of 1 differ')).toBeInTheDocument();
  });

  it('says which minion has no highstate', async () => {
    show('/compare-minions?a=web1&b=web2&tab=highstate');
    expect(await screen.findByText(/^web2: It has no highstate/)).toBeInTheDocument();
  });

  it('swaps the minions and asks for two', async () => {
    const router = show('/compare-minions?a=web1');
    expect(screen.getByText('Choose two minions.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Swap the minions' }));
    await waitFor(() => expect(router.state.location.search).toBe('?b=web1'));
    expect(screen.getByLabelText('Second minion')).toHaveValue('web1');
  });
});
