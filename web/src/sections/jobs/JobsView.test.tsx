import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Link, RouterProvider, createMemoryRouter } from 'react-router-dom';

import JobsView from './JobsView.tsx';
import { EventsView } from '../events';
import { ReturnsView } from '../returns';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get },
  isApiError: (error: unknown) => Boolean((error as { status?: number }).status),
}));
vi.mock('src/api/preferences.ts', () => ({ usePreferences: () => ({}) }));
vi.mock('src/components/AccessNote.tsx', () => ({ default: () => null }));
vi.mock('src/components/savedFilters/SavedFilters.tsx', () => ({ default: () => null }));
vi.mock('src/hooks/saltReturn/useFetchFunKeys.ts', () => ({
  default: () => ({ funKeys: NO_KEYS, loading: false, error: null, isEmpty: false, refresh }),
}));
const downloadBlob = vi.hoisted(() => vi.fn());
vi.mock('src/utils/downloadBlob.ts', () => ({ downloadBlob }));
const { NO_KEYS, refresh } = vi.hoisted(() => ({ NO_KEYS: [], refresh: vi.fn() }));

const page = (results: object[], count = results.length) => ({
  data: { results, paging: { num_pages: Math.ceil(count / 25), count } },
});
const job = {
  jid: '20261222000000000001',
  alter_time: '2026-12-22T12:00:00Z',
  load: {
    fun: 'state.apply',
    arguments: 'gtad test=True',
    user: 'ann',
    tgt: ['web1', 'web2', 'web3'],
    tgt_count: 5,
  },
};

const show = (path: string) => {
  const router = createMemoryRouter(
    [
      {
        path: '/jobs',
        element: (
          <>
            <Link to="/jobs?filter=777">linked</Link>
            <JobsView />
          </>
        ),
      },
      { path: '/returns', element: <ReturnsView /> },
      { path: '/events', element: <EventsView /> },
    ],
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
const requests = () =>
  mocks.get.mock.calls
    .filter(([url]) => url !== '/api/v1/jobs/counts')
    .map(([, options]) => options.params);
const lastRequest = () => requests().at(-1);

describe('the job, return and event lists', () => {
  beforeEach(() => {
    mocks.get.mockReset().mockResolvedValue(page([job], 100));
  });

  it('shows what each job ran, where and for whom', async () => {
    show('/jobs');
    expect(await screen.findByText('state.apply')).toBeInTheDocument();
    expect(screen.getByText('gtad test=True')).toBeInTheDocument();
    expect(screen.getByText('web1, web2, web3 and 2 more')).toBeInTheDocument();
    expect(screen.getByText('ann')).toBeInTheDocument();
  });

  it('marks the jobs of salt-ssh, and can show only these', async () => {
    mocks.get.mockResolvedValue(page([{ ...job, load: { ...job.load, salt_ssh: true } }]));
    show('/jobs');
    expect(await screen.findByText('salt-ssh')).toBeInTheDocument();
    expect(lastRequest().client).toBeUndefined();
    await userEvent.click(screen.getByRole('combobox', { name: 'Ran through' }));
    await userEvent.click(screen.getByRole('option', { name: 'salt-ssh' }));
    await waitFor(() => expect(lastRequest()).toMatchObject({ client: 'ssh' }));
  });

  it('shows how many minions succeeded, failed or have not answered', async () => {
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve(
        url === '/api/v1/jobs/counts'
          ? { data: { [job.jid]: { successful: 3, failed: 1, pending: 2 } } }
          : page([job])
      )
    );
    show('/jobs');
    expect(await screen.findByText('3 succeeded')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '1 failed' })).toHaveAttribute(
      'href',
      `/returns?jid=${job.jid}&success=false`
    );
    expect(screen.getByText('2 no answer')).toBeInTheDocument();
  });

  it('applies a typed search once, on the first page, and keeps the old rows meanwhile', async () => {
    const router = show('/jobs?page=3');
    await screen.findByText('state.apply');
    let answer: (value: unknown) => void = () => {};
    mocks.get.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    await userEvent.type(screen.getByLabelText('JID Search'), '2026');
    await waitFor(() => expect(requests()).toHaveLength(2));
    expect(lastRequest()).toMatchObject({ jid: '2026*', page: 1 });
    expect(router.state.location.search).toBe('?filter=2026');
    expect(screen.getByText('state.apply')).toBeInTheDocument();
    answer(page([]));
    expect(await screen.findByText('No jobs match.')).toBeInTheDocument();
  });

  it('follows links and the Back button', async () => {
    const router = show('/jobs?filter=123');
    await screen.findByText('state.apply');
    await userEvent.click(screen.getByText('linked'));
    await waitFor(() => expect(screen.getByLabelText('JID Search')).toHaveValue('777'));
    await router.navigate(-1);
    await waitFor(() => expect(screen.getByLabelText('JID Search')).toHaveValue('123'));
    // Longer than typing waits, so a leftover of it would show.
    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(router.state.location.search).toBe('?filter=123');
  });

  it('says that old jobs are left out until the filters include them', async () => {
    show('/jobs');
    expect(await screen.findByText(/last 7 days/)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('JID Search'), '202612');
    await waitFor(() => expect(screen.queryByText(/last 7 days/)).not.toBeInTheDocument());
  });

  it.each(['/jobs', '/returns', '/events'])('refreshes %s', async (path) => {
    mocks.get.mockResolvedValue(page([]));
    show(path);
    await waitFor(() => expect(screen.getByRole('button', { name: 'Refresh' })).toBeEnabled());
    expect(requests()).toHaveLength(1);
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => expect(requests()).toHaveLength(2));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      await userEvent
        .setup({ advanceTimers: vi.advanceTimersByTime })
        .click(screen.getByRole('switch', { name: 'Every 10 seconds' }));
      await vi.advanceTimersByTimeAsync(10_500);
      expect(requests()).toHaveLength(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it('exports all jobs that match, with their results', async () => {
    mocks.get.mockImplementation(
      (url: string, { params }: { params: { page: number; per_page: number } }) =>
        Promise.resolve(
          url === '/api/v1/jobs/counts'
            ? { data: { [job.jid]: { successful: 3, failed: 1, pending: null } } }
            : {
                data: {
                  results: [params.page === 1 ? job : { ...job, jid: '7', load: null }],
                  paging: { num_pages: params.per_page === 1000 ? 2 : 1, count: 1500 },
                },
              }
        )
    );
    show('/jobs?fun=state');
    await screen.findByText('gtad test=True');
    downloadBlob.mockReset();
    await userEvent.click(screen.getByRole('button', { name: 'Export to CSV' }));
    expect(await screen.findByText(/first 2 of 1,500 jobs/)).toBeInTheDocument();
    expect(lastRequest()).toMatchObject({ fun: 'state*', page: 2, per_page: 1000 });
    expect(requests().at(-2).until).toBe(lastRequest().until);
    const [blob, name] = downloadBlob.mock.calls[0] as [Blob, string];
    expect(name).toBe('jobs.csv');
    const lines = (await blob.text()).split('\n');
    expect(lines).toHaveLength(3);
    expect(lines[1]).toBe(
      `${job.jid},state.apply,gtad test=True,"web1, web2, web3 and 2 more",ann,3,1,,${job.alter_time}`
    );
    expect(lines[2]).toBe(`7,,,,,,,,${job.alter_time}`);
  });

  it('exports returns', async () => {
    mocks.get.mockResolvedValue(
      page([
        { jid: '1', id: 'web1', fun: 'cmd.run', arguments: '=1', success: true, alter_time: '' },
      ])
    );
    show('/returns');
    await screen.findByText('=1');
    downloadBlob.mockReset();
    await userEvent.click(screen.getByRole('button', { name: 'Export to CSV' }));
    await waitFor(() => expect(downloadBlob).toHaveBeenCalled());
    const [blob] = downloadBlob.mock.calls[0] as [Blob];
    expect((await blob.text()).split('\n')[1]).toBe("1,web1,cmd.run,'=1,Succeeded,");
  });

  it('offers common time ranges', async () => {
    const router = show('/jobs?fun=state&until=2026-01-01T00:00&page=2');
    await screen.findByText('state.apply');
    await userEvent.click(screen.getByRole('button', { name: 'Today' }));
    const params = () => new URLSearchParams(router.state.location.search);
    await waitFor(() => expect(params().get('since')).toMatch(/T00:00$/));
    expect([...params().keys()]).toEqual(['fun', 'since']);
    expect(screen.getByLabelText('From')).toHaveValue(params().get('since'));
    expect(screen.queryByText(/last 7 days\./)).not.toBeInTheDocument();
  });

  it('offers the first page when a page has nothing', async () => {
    mocks.get.mockRejectedValueOnce({ status: 404 });
    show('/jobs?page=9');
    await userEvent.click(await screen.findByRole('button', { name: 'Go to the first page' }));
    expect(await screen.findByText('state.apply')).toBeInTheDocument();
    expect(lastRequest()).toMatchObject({ page: 1 });
  });

  it('keeps old links to returns working and clears filters', async () => {
    mocks.get.mockResolvedValue(
      page([{ jid: '1', id: 'web1', fun: 'test.ping', success: false, alter_time: '' }])
    );
    const router = show('/returns?jid=1&fun=test.ping&success=false&page=1&limit=50');
    expect(await screen.findAllByText('Failed')).not.toHaveLength(0);
    expect(lastRequest()).toMatchObject({
      jid: '1*',
      fun: 'test.ping*',
      success: false,
      per_page: 50,
    });
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    await waitFor(() => expect(router.state.location.search).toBe('?limit=50'));
    expect(screen.getByLabelText('Job ID')).toHaveValue('');
  });

  it('keeps functions that ran in one command together', async () => {
    mocks.get.mockResolvedValue(
      page([{ jid: '1', id: 'web1', fun: '{state.sls,cmd.run}', success: true, alter_time: '' }])
    );
    show('/returns?fun=test.ping,{state.sls,cmd.run}');
    expect(await screen.findByRole('cell', { name: 'state.sls, cmd.run' })).toBeInTheDocument();
    // The row and the filter.
    expect(screen.getAllByText('state.sls, cmd.run')).toHaveLength(2);
    expect(screen.getAllByText('test.ping')).toHaveLength(1);
    expect(lastRequest()).toMatchObject({ fun: 'test.ping,{state.sls,cmd.run}*' });
  });

  it.each(['/jobs', '/events'])('filters %s by function and arguments', async (path) => {
    mocks.get.mockResolvedValue(page([]));
    const router = show(path);
    await userEvent.type(screen.getByLabelText('Function'), 'state.apply');
    await userEvent.type(screen.getByLabelText('Arguments'), 'gtad test=True');
    await waitFor(() =>
      expect(lastRequest()).toMatchObject({ fun: 'state.apply*', args: 'gtad test=True' })
    );
    expect(router.state.location.search).toBe('?fun=state.apply&args=gtad+test%3DTrue');
  });

  it('filters returns by arguments along with the function', async () => {
    mocks.get.mockResolvedValue(page([]));
    show('/returns?fun=state.apply');
    await userEvent.type(screen.getByLabelText('Arguments'), 'gtad');
    await waitFor(() => expect(lastRequest()).toMatchObject({ fun: 'state.apply*', args: 'gtad' }));
  });

  it('shows only one minion until its ID is changed', async () => {
    mocks.get.mockResolvedValue(page([]));
    const router = show('/returns?minion=web1');
    expect(await screen.findByText('Only this minion')).toBeInTheDocument();
    expect(screen.getByLabelText('Minion ID')).toHaveValue('web1');
    expect(lastRequest()).toMatchObject({ id: 'web1' });
    await userEvent.type(screen.getByLabelText('Minion ID'), '05');
    await waitFor(() => expect(lastRequest()).toMatchObject({ id: 'web105*' }));
    expect(router.state.location.search).toBe('?id=web105');
    expect(screen.queryByText('Only this minion')).not.toBeInTheDocument();
  });

  it('offers to look for an item of a list', async () => {
    mocks.get.mockResolvedValue(page([]));
    const clause = {
      scope: 'root',
      path: ['tgt'],
      operator: 'includes',
      value: 'web1',
      value_type: 'string',
    };
    const query = JSON.stringify({ logic: 'and', clauses: [clause] });
    show(`/jobs?load_query=${encodeURIComponent(query)}`);
    expect(await screen.findByText('list includes')).toBeInTheDocument();
    expect(JSON.parse(lastRequest().load_query)).toEqual({ logic: 'and', clauses: [clause] });
  });

  it('returns to the first page when events are sorted', async () => {
    mocks.get.mockResolvedValue(
      page([{ id: 7, tag: 'salt/auth', master_id: 'm1', alter_time: '2026-12-22T12:00:00Z' }], 100)
    );
    show('/events?tag=salt&page=2');
    await userEvent.click(await screen.findByRole('button', { name: 'Tag' }));
    await waitFor(() =>
      expect(lastRequest()).toMatchObject({ tag: 'salt*', order_by: 'tag asc', page: 1 })
    );
  });
});
