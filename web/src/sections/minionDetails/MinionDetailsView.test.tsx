import { useMemo } from 'react';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, within, waitFor } from '@testing-library/react';

import MinionDetailsView from './MinionDetailsView.tsx';

const mocks = vi.hoisted(() => ({
  post: vi.fn().mockResolvedValue({ data: {} }),
  caches: [] as { bank: string; psql_key: string; id: string }[],
  cacheError: null as Error | null,
  grains: {},
  pillar: {},
  pillarHidden: false,
  access: { all_pillar: true },
  facts: null as null | { run_name: string; facts: Record<string, unknown>; facts_at: string },
}));

vi.mock('src/api/client.ts', () => ({
  apiClient: { post: mocks.post },
  isApiError: (error: object | null) => error !== null && 'status' in error,
}));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => mocks.access }));
vi.mock('src/hooks/saltCache/useCachePaginated.ts', () => ({
  default: function useMockCache({ bank, key }: { bank?: string; key?: string }) {
    const caches = useMemo(
      () =>
        mocks.caches.filter(
          (cache) =>
            (!bank || cache.bank === bank) &&
            (!key ||
              (key.endsWith('*')
                ? cache.psql_key.startsWith(key.slice(0, -1))
                : cache.psql_key === key))
        ),
      [bank, key]
    );
    return { caches, isLoading: false, error: mocks.cacheError };
  },
}));
vi.mock('src/hooks/saltMinion/useSaltMinionID.ts', () => ({
  default: () => ({
    grains: mocks.grains,
    pillar: mocks.pillar,
    pillarHidden: mocks.pillarHidden,
    isLoading: false,
  }),
}));
vi.mock('src/hooks/saltMinion/useAnsibleFacts.ts', () => ({
  default: () => ({ data: mocks.facts, isLoading: false }),
}));
vi.mock('./AnsibleFactsView.tsx', () => ({ default: () => <div>ansible facts</div> }));
vi.mock('./CodeView.tsx', () => ({
  default: ({ cacheID }: { cacheID: string }) => <div>cache row: {cacheID}</div>,
}));
vi.mock('./CommonDetails.tsx', () => ({ default: () => <div>common details</div> }));
vi.mock('./RecentJobs.tsx', () => ({ default: () => <div>recent jobs</div> }));
vi.mock('./NetworkDetails.tsx', () => ({ default: () => <div>network details</div> }));
vi.mock('./HardwareDetails.tsx', () => ({ default: () => <div>hardware details</div> }));
vi.mock('./DataViewer.tsx', () => ({ default: () => <div>data viewer</div> }));
vi.mock('./ConformityDetailsView.tsx', () => ({ default: () => <div>conformity</div> }));

describe('MinionDetailsView', () => {
  beforeEach(() => {
    mocks.caches = [];
    mocks.cacheError = null;
    mocks.facts = null;
    mocks.pillarHidden = false;
    mocks.access = { all_pillar: true };
    mocks.post.mockReset().mockResolvedValue({ data: {} });
  });

  const renderView = (path = '/minion/minion-1') => {
    const router = createMemoryRouter([{ path: '/minion/:id', element: <MinionDetailsView /> }], {
      initialEntries: [path],
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    );
    return router;
  };

  it('explains hidden pillar and the missing tabs instead of showing errors', () => {
    mocks.pillarHidden = true;
    mocks.access = { all_pillar: false };
    mocks.cacheError = Object.assign(new Error('Permission denied'), { status: 403 });
    renderView('/minion/minion-1?tab=pillar');
    expect(screen.getByText(/doesn’t let you read the pillar of this minion/)).toBeInTheDocument();
    expect(screen.getByText(/Tabs with other cached data are missing/)).toBeInTheDocument();
    expect(screen.queryByText('data viewer')).not.toBeInTheDocument();
    expect(screen.queryByText(/Permission denied/)).not.toBeInTheDocument();
  });

  it('still shows other errors of the cache', () => {
    mocks.access = { all_pillar: false };
    mocks.cacheError = new Error('offline');
    renderView();
    expect(screen.getByText(/offline/)).toBeInTheDocument();
  });

  it('shows Ansible facts right after grains and pillar when a playbook gathered some', async () => {
    mocks.caches = [{ bank: 'other_cache', psql_key: 'minions/minion-1', id: 'other' }];
    mocks.facts = {
      run_name: 'Patch',
      facts: { ansible_kernel: '6.12.0' },
      facts_at: '2026-12-22T12:00:00Z',
    };
    renderView();

    await screen.findByRole('tab', { name: 'other_cache' });
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
      'Grains',
      'Pillar',
      'Ansible facts',
      'other_cache',
      'HighState',
    ]);
    await userEvent.setup().click(screen.getByRole('tab', { name: 'Ansible facts' }));
    expect(screen.getByText('ansible facts')).toBeInTheDocument();
  });

  it('leaves out the Ansible facts tab when there are no facts', async () => {
    renderView();

    await screen.findByRole('tab', { name: 'HighState' });
    expect(screen.queryByRole('tab', { name: 'Ansible facts' })).not.toBeInTheDocument();
  });

  it('discovers migrated tabs, prefers migrated rows, and excludes neighboring minions', async () => {
    mocks.caches = [
      { bank: 'minions/minion-1', psql_key: 'gted_sssd', id: 'legacy' },
      { bank: 'gted_sssd', psql_key: 'minions/minion-1', id: 'migrated' },
      { bank: 'other_cache', psql_key: 'minions/minion-1', id: 'other' },
      { bank: 'minions/minion-10', psql_key: 'neighbor', id: 'neighbor' },
      { bank: 'grains', psql_key: 'minion-1', id: 'grains' },
      { bank: 'pillar', psql_key: 'minion-1:dev', id: 'pillar-dev' },
      { bank: 'minions/minion-1', psql_key: 'legacy_only', id: 'legacy-only' },
    ];
    renderView();

    expect(await screen.findAllByRole('tab', { name: 'gted_sssd' })).toHaveLength(1);
    expect(screen.getByRole('tab', { name: 'other_cache' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'legacy_only' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Pillar:dev' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'neighbor' })).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('tab', { name: 'gted_sssd' }));
    expect(screen.getByText('cache row: migrated')).toBeInTheDocument();
  });

  it('says so when the cached data did not load', async () => {
    mocks.cacheError = new Error('Database error');
    renderView();
    expect(await screen.findByText(/Some tabs may be missing.*Database error/)).toBeInTheDocument();
  });

  it('labels bare-minion keys by bank and keeps distinct custom tabs', async () => {
    mocks.caches = [
      { bank: 'minions/minion-1', psql_key: 'gted_sssd', id: 'legacy' },
      { bank: 'gted_sssd', psql_key: 'minion-1', id: 'sssd' },
      { bank: 'other_cache', psql_key: 'minion-1', id: 'other' },
      { bank: 'conformity', psql_key: 'minion-1', id: 'conformity' },
    ];
    renderView();

    expect(await screen.findAllByRole('tab', { name: 'gted_sssd' })).toHaveLength(1);
    expect(screen.getByRole('tab', { name: 'other_cache' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'minion-1' })).not.toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'conformity' })).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('tab', { name: 'gted_sssd' }));
    expect(screen.getByText('cache row: sssd')).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('tab', { name: 'other_cache' }));
    expect(screen.getByText('cache row: other')).toBeInTheDocument();
  });

  it('submits highstate for the routed minion through the API client', async () => {
    const user = userEvent.setup();
    renderView();

    await user.click(screen.getByRole('button', { name: 'Run highstate on minion' }));
    expect(mocks.post).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'Run' }));

    await waitFor(() =>
      expect(mocks.post).toHaveBeenCalledWith('/api/v1/netapi/', {
        client: 'local',
        fun: 'state.apply',
        tgt: 'minion-1',
        tgt_type: 'glob',
      })
    );
  });

  const runHighstate = async () => {
    const user = userEvent.setup();
    renderView();
    await user.click(screen.getByRole('button', { name: 'Run highstate on minion' }));
    await user.click(screen.getByRole('button', { name: 'Run' }));
  };
  const state = (id: string) => `file_|-${id}_|-${id}_|-managed`;

  it.each([
    [
      'failed states',
      { [state('a')]: { result: true }, [state('b')]: { result: false } },
      /1 state failed/,
    ],
    ['finished states', { [state('a')]: { result: true } }, /1 state applied/],
    ['a run that could not start', ['Pillar failed to render'], /didn’t run: Pillar failed/],
    ['no answer', undefined, /didn’t answer/],
  ])('reports %s', async (_name, answer, message) => {
    mocks.post.mockResolvedValue({ data: { return: [{ 'minion-1': answer }] } });
    await runHighstate();
    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it('shows why a highstate request failed', async () => {
    mocks.post.mockRejectedValue(new Error('Salt is down'));
    await runHighstate();
    expect(await screen.findByText(/Couldn’t run the highstate: Salt is down/)).toBeInTheDocument();
  });

  const selected = () => screen.getByRole('tab', { selected: true }).textContent;

  it('keeps the open tab in the address, and goes back to the last one', async () => {
    mocks.caches = [{ bank: 'other_cache', psql_key: 'minions/minion-1', id: 'other' }];
    const router = renderView();
    const user = userEvent.setup();
    expect(selected()).toBe('Grains');

    await user.click(screen.getByRole('tab', { name: 'other_cache' }));
    expect(router.state.location.search).toBe('?tab=cache%3Aother_cache');
    await user.click(screen.getByRole('tab', { name: 'HighState' }));
    expect(router.state.location.search).toBe('?tab=highstate');
    await act(() => router.navigate(-1));
    expect(selected()).toBe('other_cache');
    await user.click(screen.getByRole('tab', { name: 'Grains' }));
    expect(router.state.location.search).toBe('');
  });

  it('opens the tab of a link, whatever tabs come before it', () => {
    mocks.caches = [
      { bank: 'a_cache', psql_key: 'minions/minion-1', id: 'a' },
      { bank: 'pillar', psql_key: 'minions/minion-1', id: 'pillar' },
      { bank: 'highstate', psql_key: 'minions/minion-1', id: 'same-name' },
    ];
    renderView('/minion/minion-1?tab=highstate');
    expect(selected()).toBe('HighState');
    expect(screen.getByText('conformity')).toBeInTheDocument();
  });

  it('opens the first tab when the minion lacks the tab of a link', () => {
    renderView('/minion/minion-1?tab=cache%3Agone');
    expect(selected()).toBe('Grains');
  });

  it('forgets the filter of the states when another tab opens', async () => {
    const router = renderView('/minion/minion-1?tab=highstate&filter=failed');
    await userEvent.setup().click(screen.getByRole('tab', { name: 'Pillar' }));
    expect(router.state.location.search).toBe('?tab=pillar');
  });

  const preview = async (answer: unknown) => {
    mocks.post.mockResolvedValue({ data: { return: [{ 'minion-1': answer }] } });
    const user = userEvent.setup();
    const router = renderView();
    await user.click(screen.getByRole('button', { name: 'Preview highstate on minion' }));
    return { user, router };
  };
  const PENDING = {
    [state('a')]: { result: null, changes: { diff: 'New file' }, __run_num__: 0 },
    [state('b')]: { result: true, changes: {}, __run_num__: 1 },
  };

  it('previews a highstate with test=True and shows what would change', async () => {
    const { user } = await preview(PENDING);
    const dialog = within(await screen.findByRole('dialog'));
    expect(mocks.post).toHaveBeenCalledExactlyOnceWith('/api/v1/netapi/', {
      client: 'local',
      fun: 'state.apply',
      tgt: 'minion-1',
      tgt_type: 'glob',
      kwarg: { test: true },
    });
    expect(dialog.getByText(/^1 state would change\./)).toBeInTheDocument();
    expect(dialog.getByText('a', { selector: 'p' })).toBeInTheDocument();
    expect(dialog.queryByText('b', { selector: 'p' })).not.toBeInTheDocument();
    await user.click(dialog.getByRole('button', { name: 'All: 2' }));
    expect(dialog.getByText('b', { selector: 'p' })).toBeInTheDocument();
  });

  it('asks again before it runs a previewed highstate', async () => {
    const { user } = await preview(PENDING);
    await user.click(await screen.findByRole('button', { name: 'Run highstate…' }));
    await user.click(await screen.findByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledTimes(2);
    expect(mocks.post.mock.calls[1][1]).not.toHaveProperty('kwarg');
  });

  it.each([
    ['no changes', { [state('b')]: PENDING[state('b')] }, /^Nothing would change\./],
    [
      'failed states',
      { ...PENDING, [state('c')]: { result: false, changes: {} } },
      /^1 state would change, but 1 state failed in the preview/,
    ],
    ['a preview that could not start', ['Pillar failed'], /preview didn’t run: Pillar failed/],
    ['a preview without an answer', undefined, /didn’t answer in time. The preview may/],
  ])('reports %s', async (_name, answer, message) => {
    await preview(answer);
    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it('drops the preview of one minion when another one opens', async () => {
    const { router } = await preview(PENDING);
    await screen.findByRole('dialog');
    await act(() => router.navigate('/minion/minion-2'));
    expect(screen.queryByText(/Highstate preview for/)).not.toBeInTheDocument();
  });
});
