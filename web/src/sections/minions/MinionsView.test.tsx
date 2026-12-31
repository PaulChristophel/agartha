import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import MinionsView from './MinionsView.tsx';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  delete: vi.fn(),
  deleteKeys: vi.fn(),
  download: vi.fn(),
  access: { all_pillar: true, pillar_targets: [] as string[], cache_flush: true },
}));

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get, post: mocks.post, delete: mocks.delete, isAxiosError: () => false },
  isApiError: () => false,
}));
vi.mock('src/hooks/netapi/wheel/useDeleteKeyDict.ts', () => ({
  default: () => ({ deleteKeys: mocks.deleteKeys }),
}));

vi.mock('src/api/preferences.ts', () => ({ usePreferences: () => ({}) }));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => mocks.access }));
vi.mock('src/components/AccessNote.tsx', () => ({ default: () => null }));
vi.mock('src/components/savedFilters/SavedFilters.tsx', () => ({ default: () => null }));
vi.mock('src/utils/downloadBlob.ts', () => ({ downloadBlob: mocks.download }));

const minions = ['web1', 'web2'].map((name) => ({
  id: `id-${name}`,
  minion_id: name,
  alter_time: '2026-12-19T17:20:41Z',
  grains: { os: 'Debian' },
}));
let answer: () => Promise<unknown>;

/** The requests for minions, without those for the lists of grains and pillar keys. */
const requests = () =>
  mocks.get.mock.calls
    .filter(([url]) => url === '/api/v1/salt_minion')
    .map(([, options]) => options.params);

const show = (path = '/minions') => {
  const router = createMemoryRouter(
    [{ path: '/minions', element: <MinionsView /> }, { path: '/run' }],
    {
      initialEntries: [path],
    }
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

describe('MinionsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.access = { all_pillar: true, pillar_targets: [], cache_flush: true };
    answer = () =>
      Promise.resolve({
        data: { results: minions, paging: { num_pages: 2, count: 60 } },
      });
    mocks.get.mockImplementation((url: string) =>
      url === '/api/v1/salt_minion'
        ? answer()
        : Promise.resolve({ data: { results: ['os'], paging: {} } })
    );
    mocks.post.mockResolvedValue({ data: {} });
    mocks.delete.mockResolvedValue({ data: {} });
    mocks.deleteKeys.mockResolvedValue(undefined);
  });

  const noPillarKeys = () =>
    mocks.get.mockImplementation((url: string) =>
      url === '/api/v1/salt_minion'
        ? answer()
        : Promise.resolve({
            data: { results: url.endsWith('pillar_keys') ? [] : ['os'], paging: {} },
          })
    );

  it('explains hidden pillar and does not look for its keys again', async () => {
    noPillarKeys();
    mocks.access = { all_pillar: false, pillar_targets: ['db*'], cache_flush: true };
    answer = () =>
      Promise.resolve({
        data: {
          results: [{ ...minions[0], pillar: { role: null }, pillar_hidden: true }],
          paging: { num_pages: 1, count: 1 },
        },
      });
    show('/minions?pillar_keys=role');
    expect(await screen.findByRole('cell', { name: 'Hidden' })).toBeInTheDocument();
    expect(screen.getByText(/only lets you read the pillar of db\*\./)).toBeInTheDocument();
    expect(mocks.post).not.toHaveBeenCalled();
  });

  it('looks for pillar keys again if there are none and nothing is hidden', async () => {
    noPillarKeys();
    show();
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(screen.queryByText(/lets you read the pillar/)).not.toBeInTheDocument();
  });

  const renderAndSelect = async (path?: string) => {
    show(path);
    await screen.findByText('web1');
    expect(screen.getByRole('button', { name: 'run' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'refresh' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'delete' })).toBeDisabled();
    await userEvent.click(screen.getAllByRole('checkbox')[1]);
  };

  const confirmDelete = async () => {
    await userEvent.click(screen.getByRole('button', { name: 'delete' }));
    expect(mocks.deleteKeys).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }));
  };

  it('deletes after confirming, then reloads the first page', async () => {
    await renderAndSelect('/minions?page=2');
    await confirmDelete();
    await waitFor(() => expect(requests().at(-1)).toMatchObject({ page: 1 }));
    expect(mocks.deleteKeys).toHaveBeenCalledWith({ match: { minions: ['web1'] } });
    expect(mocks.delete).toHaveBeenCalledWith('/api/v1/salt_cache/uuid/id-web1');
  });

  it('does not offer to delete without the permission for the cache', async () => {
    mocks.access.cache_flush = false;
    await renderAndSelect();
    expect(screen.getByRole('button', { name: 'refresh' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'delete' })).toBeDisabled();
    expect(
      screen.getByLabelText(/needs Salt’s permission to delete cached data/)
    ).toBeInTheDocument();
  });

  it('keeps the cached data when the key was not deleted', async () => {
    mocks.deleteKeys.mockRejectedValue(new Error('No permission'));
    await renderAndSelect();
    await confirmDelete();
    expect(await screen.findByText(/nothing was deleted: No permission/)).toBeInTheDocument();
    expect(mocks.delete).not.toHaveBeenCalled();
  });

  it('names minions whose cached data could not be deleted', async () => {
    mocks.delete.mockRejectedValue(new Error('Database error'));
    await renderAndSelect();
    await confirmDelete();
    expect(
      await screen.findByText(/not the cached data of web1 \(Database error\)/)
    ).toBeInTheDocument();
  });

  it('shows why a refresh failed', async () => {
    mocks.post.mockRejectedValue(new Error('Salt is down'));
    await renderAndSelect();
    await userEvent.click(screen.getByRole('button', { name: 'refresh' }));
    expect(await screen.findByText(/Couldn’t refresh 1 minion: Salt is down/)).toBeInTheDocument();
  });

  it('applies a typed ID once, on the first page', async () => {
    const router = show('/minions?page=2');
    await screen.findByText('web1');
    await userEvent.type(screen.getByLabelText('Minion ID'), 'web');
    await waitFor(() => expect(router.state.location.search).toBe('?minion_id=web'));
    await waitFor(() => expect(requests()).toHaveLength(2));
    expect(requests()[1]).toMatchObject({ minion_id: 'web*', page: 1, per_page: 50 });
  });

  it('restores the filters with the Back button', async () => {
    const router = show('/minions?grain_filters=os:Debian::string&page=2');
    await screen.findByText('web1');
    expect(requests()[0].jsonpath_grains_filter).toContain('Debian::string');
    await userEvent.click(screen.getByTestId('CancelIcon'));
    await waitFor(() => expect(router.state.location.search).toBe(''));
    await router.navigate(-1);
    expect(await screen.findByText('os:Debian::string')).toBeInTheDocument();
    expect(router.state.location.search).toContain('page=2');
  });

  it('adds filters and refuses values with commas', async () => {
    const router = show('/minions?page=2');
    await screen.findByText('web1');
    const value = screen.getAllByLabelText('Value')[0];
    await userEvent.type(screen.getByLabelText('WHERE Grain'), 'os');
    await userEvent.type(value, 'a,b{Enter}');
    expect(screen.getByText('Values can’t contain commas')).toBeInTheDocument();
    expect(router.state.location.search).toBe('?page=2');
    await userEvent.clear(value);
    await userEvent.type(value, 'Debian{Enter}');
    await waitFor(() =>
      expect(Object.fromEntries(new URLSearchParams(router.state.location.search))).toEqual({
        grain_filters: 'os:Debian::string',
      })
    );
  });

  it('drops the order when the shown grains change', async () => {
    const router = show('/minions?grain_keys=os&order_by=grains.os+asc&page=2');
    await screen.findByText('web1');
    await userEvent.type(screen.getByLabelText('SELECT Grain'), 'kernel{Enter}');
    await waitFor(() => expect(router.state.location.search).toBe('?grain_keys=os%2Ckernel'));
  });

  it('selects all minions that match, and runs on them', async () => {
    const all = ['web1', 'web2', 'web3'].map((name) => ({ id: `id-${name}`, minion_id: name }));
    const router = show('/minions?minion_id=web&grain_keys=os');
    await screen.findByText('web1');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select this page' }));
    answer = () => Promise.resolve({ data: { results: all, paging: { num_pages: 1, count: 3 } } });
    await userEvent.click(screen.getByRole('button', { name: 'Select all 60 that match' }));
    expect(await screen.findByText('3 minions selected, on all pages.')).toBeInTheDocument();
    expect(requests().at(-1)).toMatchObject({ minion_id: 'web*', page: 1, per_page: 1000 });
    expect(requests().at(-1).jsonpath_grains).toBeUndefined();

    // A single one can still be left out.
    await userEvent.click(screen.getAllByRole('checkbox')[1]);
    expect(screen.getByText('2 minions selected, on all pages.')).toBeInTheDocument();

    // Deleting them takes more than a click.
    await userEvent.click(screen.getByRole('button', { name: 'delete' }));
    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Type 2 to delete all of them'), '2');
    expect(screen.getByRole('button', { name: 'Delete' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(mocks.deleteKeys).not.toHaveBeenCalled();
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    await userEvent.click(screen.getByRole('button', { name: 'run' }));
    expect(router.state.location.search).toBe('?tgt=web2%2Cweb3&tgt_type=list');
  });

  it('asks before it refreshes many minions', async () => {
    show();
    await screen.findByText('web1');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select this page' }));
    const all = Array.from({ length: 60 }, (_, i) => ({ id: `${i}`, minion_id: `m${i}` }));
    answer = () => Promise.resolve({ data: { results: all, paging: { num_pages: 1, count: 60 } } });
    await userEvent.click(screen.getByRole('button', { name: /^Select all/ }));
    await screen.findByText('60 minions selected, on all pages.');
    await userEvent.click(screen.getByRole('button', { name: 'refresh' }));
    expect(mocks.post).not.toHaveBeenCalledWith('/api/v1/netapi/', expect.anything());
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => expect(mocks.post.mock.calls.at(-1)?.[1][0].tgt).toHaveLength(60));
  });

  it('keeps the page selected when the others fail to load', async () => {
    show();
    await screen.findByText('web1');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select this page' }));
    answer = () => Promise.reject(new Error('Database error'));
    await userEvent.click(screen.getByRole('button', { name: /^Select all/ }));
    expect(
      await screen.findByText('Couldn’t select all minions: Database error')
    ).toBeInTheDocument();
    expect(screen.getByText('2 minions on this page selected.')).toBeInTheDocument();
  });

  it('forgets the selection when the list changes', async () => {
    await renderAndSelect();
    expect(screen.getByRole('button', { name: 'delete' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: /next page/i }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'delete' })).toBeDisabled());
  });

  it('says so when nothing matches or the list fails', async () => {
    answer = () => Promise.resolve({ data: { results: [], paging: { num_pages: 0, count: 0 } } });
    show();
    expect(await screen.findByText('No minions match.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export to CSV' })).toBeDisabled();
  });

  it('exports all pages and shows failures', async () => {
    show();
    await screen.findByText('web1');
    await userEvent.click(screen.getByRole('button', { name: 'Export to CSV' }));
    await waitFor(() => expect(mocks.download).toHaveBeenCalled());
    expect(requests().slice(1)).toMatchObject([
      { page: 1, per_page: 1000 },
      { page: 2, per_page: 1000 },
    ]);
    answer = () => Promise.reject(new Error('Database error'));
    await userEvent.click(screen.getByRole('button', { name: 'Export to CSV' }));
    expect(
      await screen.findByText(/Couldn’t export the minions: Database error/)
    ).toBeInTheDocument();
  });
});
