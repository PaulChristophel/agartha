import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useLocation, useNavigate, MemoryRouter } from 'react-router-dom';

import { apiClient } from 'src/api/client.ts';

import ConformityView from './ConformityView.tsx';

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: vi.fn(), post: vi.fn() },
  isApiError: (error: unknown) => typeof (error as { status?: unknown }).status === 'number',
}));

const LIST = '/api/v1/conformity';
const SUMMARY = '/api/v1/conformity/summary';
const FAILING = '/api/v1/conformity/failing_states';
const REFRESH = '/api/v1/conformity/refresh';
const get = vi.mocked(apiClient.get);
const post = vi.mocked(apiClient.post);

const row = {
  id: 'web1',
  alter_time: '2026-01-02T03:04:05Z',
  true_count: 12,
  false_count: 3,
  changed_count: 0,
  unchanged_count: 12,
  success: false,
  status: 'non_conforming',
};

const summary = {
  total: 150,
  conforming: 100,
  non_conforming: 40,
  failed_to_run: 6,
  no_highstate: 4,
  changed: 9,
  stale: 2,
  stale_days: 7,
};

let refreshedAt: string;
let refreshStatus: string;
let respond: () => Promise<unknown>;

const listRequests = () =>
  get.mock.calls
    .filter(([url]) => url === LIST)
    .map(([, config]) => config?.params as Record<string, unknown>);
const lastRequest = () => listRequests().at(-1);

function Address() {
  const navigate = useNavigate();
  return (
    <>
      <output>{useLocation().search}</output>
      <button type="button" onClick={() => void navigate(-1)}>
        Back
      </button>
    </>
  );
}

const open = async (search = '') => {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <MemoryRouter initialEntries={[`/conformity${search}`]}>
        <Address />
        <ConformityView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await screen.findByRole('table');
};

const choose = async (status: string) => {
  await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
  await userEvent.click(await screen.findByRole('option', { name: status }));
};

describe('ConformityView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    refreshStatus = 'available';
    refreshedAt = new Date().toISOString();
    respond = () =>
      Promise.resolve({ data: { results: [row], paging: { num_pages: 3, count: 150 } } });
    get.mockImplementation((url) => {
      if (url === LIST) return respond();
      if (url === SUMMARY) {
        return Promise.resolve({ data: { ...summary, refreshed_at: refreshedAt } });
      }
      if (url === REFRESH) return Promise.resolve({ data: { status: refreshStatus, message: '' } });
      if (url === `${FAILING}/minions`) return Promise.resolve({ data: ['web1', 'web2', 'web6'] });
      if (url === FAILING) {
        return Promise.resolve({
          data: [
            {
              state: 'pkg.installed',
              state_id: 'nginx',
              sls: 'web',
              minions: 7,
              examples: ['web1', 'web2'],
            },
          ],
        });
      }
      return Promise.reject(new Error('Not expected'));
    });
  });

  it('shows the most failures first and links counts to the filtered details', async () => {
    await open();
    expect(await screen.findByText(/Data as of/)).toBeVisible();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(lastRequest()).toMatchObject({ order_by: 'status asc,false_count desc', page: 1 });
    expect(screen.getByRole('link', { name: '3 failed on web1' })).toHaveAttribute(
      'href',
      '/conformity/web1?filter=failed'
    );
    expect(screen.queryByRole('link', { name: '0 changed on web1' })).not.toBeInTheDocument();
  });

  it('loads the most common failing states on demand', async () => {
    await open();
    const button = await screen.findByRole('button', { name: /most common failing states/ });
    expect(get.mock.calls.some(([url]) => url === FAILING)).toBe(false);
    await userEvent.click(button);
    const table = await screen.findByRole('table', { name: 'Most common failing states' });
    expect(within(table).getByText('pkg.installed')).toBeInTheDocument();
    expect(within(table).getByRole('link', { name: 'web2' })).toHaveAttribute(
      'href',
      '/conformity/web2?filter=failed'
    );
  });

  it('lists all minions of a failing state to run a command on them', async () => {
    await open();
    await userEvent.click(
      await screen.findByRole('button', { name: /most common failing states/ })
    );
    await userEvent.click(await screen.findByRole('button', { name: /^Show the 7 minions/ }));
    const dialog = within(await screen.findByRole('dialog'));
    expect(await dialog.findByText('3 of 3 selected')).toBeInTheDocument();
    expect(get).toHaveBeenCalledWith(
      `${FAILING}/minions`,
      expect.objectContaining({
        params: { state: 'pkg.installed', state_id: 'nginx', sls: 'web' },
      })
    );
    await userEvent.click(dialog.getByRole('checkbox', { name: 'Select web2' }));
    expect(dialog.getByRole('link', { name: 'Run a command on these' })).toHaveAttribute(
      'href',
      '/run?tgt=web1%2Cweb6&tgt_type=list'
    );
    expect(dialog.getByRole('link', { name: 'Run this state' })).toHaveAttribute(
      'href',
      '/run?tgt=web1%2Cweb6&tgt_type=list&fun=state.sls_id&args=nginx%2Cweb'
    );
  });

  it('sorts counts from high to low first', async () => {
    await open();
    await userEvent.click(screen.getByRole('button', { name: 'Changed' }));
    await waitFor(() => expect(lastRequest()).toMatchObject({ order_by: 'changed_count desc' }));
    await userEvent.click(screen.getByRole('button', { name: 'Changed' }));
    await waitFor(() => expect(lastRequest()).toMatchObject({ order_by: 'changed_count asc' }));
  });

  it('returns to the first page when a filter changes, and undoes that with Back', async () => {
    await open('?page=3&limit=50');
    expect(lastRequest()).toMatchObject({ page: 3 });
    await choose('Non-conforming');
    await waitFor(() => expect(lastRequest()).toMatchObject({ page: 1, status: 'non_conforming' }));
    await userEvent.click(screen.getByRole('button', { name: 'Back' }));
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('?page=3&limit=50'));
    expect(screen.getByRole('combobox', { name: 'Status' })).toHaveTextContent('All');
  });

  it('searches once typing stops, without adding wildcards to the address', async () => {
    await open('?id=db**');
    const input = screen.getByRole('textbox', { name: 'Minion ID' });
    expect(input).toHaveValue('db');
    expect(lastRequest()).toMatchObject({ id: 'db*' });
    const before = listRequests().length;
    await userEvent.clear(input);
    await userEvent.type(input, 'web');
    await waitFor(() => expect(lastRequest()).toMatchObject({ id: 'web*' }));
    expect(listRequests()).toHaveLength(before + 1);
    expect(screen.getByRole('status')).toHaveTextContent(/^\?id=web$/);
  });

  it('restores the search text with Back after the filters are cleared', async () => {
    await open('?id=web');
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const input = screen.getByRole('textbox', { name: 'Minion ID' });
    expect(input).toHaveValue('');
    await userEvent.click(screen.getByRole('button', { name: 'Back' }));
    await waitFor(() => expect(input).toHaveValue('web'));
    // The delayed search must not clear it again.
    await new Promise((resolve) => {
      setTimeout(resolve, 400);
    });
    expect(input).toHaveValue('web');
    expect(screen.getByRole('status')).toHaveTextContent('?id=web');
  });

  it('explains minions without states', async () => {
    const empty = { true_count: 0, false_count: 0, changed_count: 0, unchanged_count: 0 };
    respond = () =>
      Promise.resolve({
        data: {
          results: [
            { ...row, ...empty, id: 'broken', status: 'failed_to_run' },
            { ...row, ...empty, id: 'new', status: 'no_highstate', alter_time: null },
          ],
          paging: { num_pages: 1, count: 2 },
        },
      });
    await open();
    const broken = screen.getByRole('row', { name: /broken/ });
    expect(broken).toHaveTextContent('Failed to run');
    expect(within(broken).getByRole('button', { name: 'expand row' })).toBeVisible();
    expect(screen.getByRole('link', { name: 'broken' })).toHaveAttribute(
      'href',
      '/conformity/broken'
    );
    const unseen = screen.getByRole('row', { name: /new/ });
    expect(unseen).toHaveTextContent('Never');
    expect(within(unseen).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'new' })).toHaveAttribute('href', '/minion/new');
  });

  it('replaces the status of older links', async () => {
    await open('?success=false');
    expect(lastRequest()).toMatchObject({ status: 'non_conforming' });
    await choose('All');
    await waitFor(() => expect(lastRequest()?.status).toBeUndefined());
    expect(screen.getByRole('status')).toBeEmptyDOMElement();
  });

  it('replaces all filters with the chosen total, and removes it with a second click', async () => {
    await open('?id=web&since=2026-01-01T00:00&page=2');
    await userEvent.click(await screen.findByRole('button', { name: /^2\s*Stale/ }));
    await waitFor(() => expect(lastRequest()).toMatchObject({ stale: true, page: 1 }));
    expect(lastRequest()?.id).toBeUndefined();
    expect(screen.getByRole('status')).toHaveTextContent(/^\?stale=true$/);
    const tile = screen.getByRole('button', { name: /Stale/, pressed: true });
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeEnabled();
    await userEvent.click(tile);
    await waitFor(() => expect(screen.getByRole('status')).toBeEmptyDOMElement());
    expect(screen.getByRole('button', { name: /All minions/, pressed: true })).toBeVisible();
  });

  it('marks old check-ins, counted from when the data was collected', async () => {
    refreshedAt = '2026-01-10T03:04:05Z';
    respond = () =>
      Promise.resolve({
        data: {
          results: [
            { ...row, id: 'old', alter_time: '2026-01-02T03:04:05Z' },
            { ...row, id: 'recent', alter_time: '2026-01-09T03:04:05Z' },
          ],
          paging: { num_pages: 1, count: 2 },
        },
      });
    await open();
    expect(await screen.findByText(/\(stale\)/)).toBeVisible();
    expect(screen.getByRole('row', { name: /old/ })).toHaveTextContent('(stale)');
    expect(screen.getByRole('row', { name: /recent/ })).not.toHaveTextContent('(stale)');
  });

  it('warns only about data that is over a day old', async () => {
    refreshedAt = new Date(Date.now() - 3 * 24 * 60 * 60_000).toISOString();
    await open();
    expect(await screen.findByRole('alert')).toHaveTextContent(/Data as of .*3 days ago/);
  });

  it('says when nothing matches', async () => {
    respond = () => Promise.reject(Object.assign(new Error('Not found'), { status: 404 }));
    await open();
    expect(screen.getByText('No minions match.')).toBeVisible();
  });

  it('reloads the table once the refresh is done', async () => {
    await open();
    const before = listRequests().length;
    post.mockImplementation(() => {
      refreshStatus = 'pending';
      return Promise.resolve({ data: { status: 'success', message: '' } });
    });
    await userEvent.click(screen.getByRole('button', { name: 'Refresh Table' }));
    expect(await screen.findByRole('button', { name: 'Refreshing...' })).toBeDisabled();
    expect(listRequests()).toHaveLength(before);
    refreshStatus = 'available';
    expect(
      await screen.findByRole('button', { name: 'Refresh Table' }, { timeout: 3000 })
    ).toBeEnabled();
    await waitFor(() => expect(listRequests()).toHaveLength(before + 1));
  });

  it('shows why a refresh failed', async () => {
    await open();
    post.mockRejectedValue(new Error('Not allowed'));
    await userEvent.click(screen.getByRole('button', { name: 'Refresh Table' }));
    expect(await screen.findByText(/Not allowed/)).toBeVisible();
    expect(screen.getByRole('button', { name: 'Refresh Table' })).toBeEnabled();
  });
});
