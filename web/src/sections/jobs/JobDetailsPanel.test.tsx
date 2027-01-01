import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, afterEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, cleanup } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import JobDetailsPanel from './JobDetailsPanel.tsx';

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: api,
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

it('keeps unknown counts distinct, filters returns locally, and preserves results on refresh errors', async () => {
  const user = userEvent.setup();
  const job = {
    data: {
      jid: 'job-1',
      load: { fun: 'test.ping' },
      returns: [
        { id: 'alpha', success: true, alter_time: null, return: null, full_ret: null },
        { id: 'beta', success: false, alter_time: null, return: null, full_ret: null },
      ],
      targeted_count: null,
      pending_count: null,
      returned_count: 2,
      successful_count: 1,
      failed_count: 1,
      started_at: null,
      last_return_at: null,
    },
  };
  let offline = true;
  api.get.mockImplementation(async (url: string) => {
    if (!url.startsWith('/api/v1/salt_return/')) return job;
    if (offline) throw new Error('offline');
    return { data: { return: 'failed', full_ret: null } };
  });
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: 0, retry: false } } });
  render(
    <MemoryRouter>
      <QueryClientProvider client={client}>
        <JobDetailsPanel jid="job-1" />
      </QueryClientProvider>
    </MemoryRouter>
  );
  expect(await screen.findByText('Targeted: Unknown')).toBeInTheDocument();
  expect(screen.getByText('No return received: Unknown')).toBeInTheDocument();
  expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
  await user.type(screen.getByLabelText('Search minion ID'), 'beta');
  expect(screen.queryByText('alpha')).not.toBeInTheDocument();
  expect(screen.getByText('beta')).toBeInTheDocument();
  // Only the output that is opened is loaded.
  expect(api.get).toHaveBeenCalledTimes(1);
  expect(api.get.mock.calls[0][1]).toMatchObject({ params: { load_output: false } });
  await user.click(screen.getByText('Return', { exact: true }));
  expect(await screen.findByText(/Couldn’t load the output/)).toBeInTheDocument();
  offline = false;
  await user.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('failed')).toBeInTheDocument();
  expect(api.get).toHaveBeenCalledTimes(3);
  expect(api.get.mock.calls[2][0]).toBe('/api/v1/salt_return/job-1/beta');
  expect(api.get.mock.calls[2][1]).toMatchObject({
    params: { load_return: true, load_full_ret: false },
  });
  api.get.mockRejectedValue(new Error('offline'));
  await user.click(screen.getByRole('button', { name: 'Refresh' }));
  expect(
    await screen.findByText('Could not refresh. Showing previously loaded results.')
  ).toBeInTheDocument();
  expect(screen.getByRole('cell', { name: 'beta' })).toBeInTheDocument();
});

it('waits for a job on the master, which Salt records when it finishes', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  api.get.mockRejectedValue(Object.assign(new Error('missing'), { status: 404 }));
  const show = (onMaster: boolean) =>
    render(
      <MemoryRouter>
        <QueryClientProvider client={new QueryClient()}>
          <JobDetailsPanel jid="job-1" submittedAt={Date.now()} onMaster={onMaster} />
        </QueryClientProvider>
      </MemoryRouter>
    );

  show(true);
  await vi.advanceTimersByTimeAsync(10 * 60_000);
  expect(screen.getByText(/is running on the Salt master/)).toBeInTheDocument();
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  cleanup();

  show(false);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(screen.getByRole('alert')).toBeInTheDocument();
});

it('finds a running playbook by its job, shows what it did and stops it', async () => {
  const user = userEvent.setup();
  const script = '# Agartha playbook 4 version 2 run ab12\n…';
  let found = true;
  api.get.mockImplementation((_url: string, options?: { params?: { tag?: string } }) => {
    const tag = options?.params?.tag;
    const event = (data: unknown) =>
      Promise.resolve({ data: { results: [{ data, alter_time: new Date().toISOString() }] } });
    if (found && tag === 'salt/run/2026/new') {
      return event({ fun: 'runner.salt.cmd', fun_args: ['cmd.run_all', script] });
    }
    if (tag === 'agartha/playbook/ab12') {
      return event({ tasks: 2, lines: ['TASK [Install]', 'changed: [web1]', 'TASK [Restart]'] });
    }
    return Promise.reject(Object.assign(new Error('missing'), { status: 404 }));
  });
  api.post.mockResolvedValue({ data: { stopping: true } });
  const show = () =>
    render(
      <MemoryRouter>
        <QueryClientProvider client={new QueryClient()}>
          <JobDetailsPanel jid="2026" />
        </QueryClientProvider>
      </MemoryRouter>
    );
  show();
  expect(await screen.findByText(/Tasks started: 2/)).toBeInTheDocument();
  expect(screen.getByText('changed: [web1]')).toBeInTheDocument();
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Stop' }));
  expect(api.post).not.toHaveBeenCalled();
  await user.click(await screen.findByRole('button', { name: 'Stop' }));
  expect(await screen.findByRole('button', { name: 'Stopping…' })).toBeDisabled();
  expect(api.post.mock.calls[0][0]).toBe('/api/v1/runs/master/ab12/stop');
  cleanup();

  found = false;
  show();
  expect(await screen.findByRole('alert')).toHaveTextContent('Could not load job details');
});

it('lists the minions that never answered', async () => {
  const user = userEvent.setup();
  api.get.mockResolvedValue({
    data: {
      jid: 'job-1',
      load: { fun: 'test.ping', tgt: '*' },
      returns: [
        { id: 'alpha', fun: 'test.ping', success: true, alter_time: null },
        { id: 'gamma', fun: 'test.ping', success: false, alter_time: null },
      ],
      targets: ['alpha', 'beta', 'gamma'],
      targeted_count: 3,
      pending_count: 1,
      returned_count: 2,
      successful_count: 1,
      failed_count: 1,
      started_at: null,
      last_return_at: null,
    },
  });
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <JobDetailsPanel jid="job-1" />
      </QueryClientProvider>
    </MemoryRouter>
  );
  expect(await screen.findByRole('row', { name: /^beta No return/ })).toBeVisible();
  expect(screen.getAllByRole('row').map((row) => row.textContent?.slice(0, 5))).toEqual([
    'Minio',
    'alpha',
    'betaN',
    'gamma',
  ]);
  await user.click(screen.getByRole('combobox', { name: 'Status' }));
  await user.click(screen.getByRole('option', { name: 'No return' }));
  expect(screen.getAllByRole('row')).toHaveLength(2);
  expect(screen.getByRole('cell', { name: 'beta' })).toBeVisible();
});

it('explains returns with pillar that Salt hides', async () => {
  const row = { id: 'web1', jid: '7', fun: 'pillar.items', success: true, alter_time: null };
  api.get.mockResolvedValue({
    data: {
      jid: '7',
      load: { fun: 'pillar.items' },
      returns: [
        { ...row, pillar_hidden: true },
        { ...row, id: 'web2' },
      ],
      targeted_count: 2,
      pending_count: 0,
      returned_count: 2,
      successful_count: 2,
      failed_count: 0,
      started_at: null,
      last_return_at: null,
    },
  });
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <JobDetailsPanel jid="7" />
      </QueryClientProvider>
    </MemoryRouter>
  );
  expect(await screen.findByText(/contains pillar that Salt doesn’t let you read/)).toBeVisible();
  // Only the other minion offers its output.
  expect(screen.getAllByText('Full return')).toHaveLength(1);
});
