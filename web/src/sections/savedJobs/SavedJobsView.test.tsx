import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import SavedJobsView from './SavedJobsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));

vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({
  apiClient: { ...mocks, isAxiosError: () => false },
  isApiError: () => false,
}));

const job = {
  id: 3,
  name: 'Ping',
  description: '',
  command: {
    client: 'local',
    async: false,
    batch: '',
    timeout: '',
    tgt: 'web*',
    tgtType: 'glob',
    fun: 'test.ping',
    args: [],
    kwargs: {},
  },
  playbook: null,
  shared: true,
  teams: [],
  owner: 'someone',
  editable: false,
  manageable: false,
  edited_by: '',
};

const playbooks = [{ id: 12, name: 'Site', owner: 'someone', version: 7, shared: true, teams: [] }];
const playbookJob = {
  ...job,
  id: 5,
  name: 'Update',
  command: { client: '', tgt: '', fun: '', args: [], kwargs: {} },
  playbook: {
    playbook_id: 12,
    version: 3,
    place: 'minions',
    tgt: 'db*',
    tgtType: 'glob',
    groups: [],
    variables: {},
    tags: '',
    skipTags: '',
    check: false,
  },
};
const finished = {
  id: 4,
  state: 'failed',
  jid: '',
  message: 'No minions matched the target.',
  problems: [],
};

let queued: object[] = [];

const renderJobs = async (jobs: object[], path = '/saved-jobs') => {
  mocks.get.mockImplementation((url: string, config?: { params?: { queued?: boolean } }) => {
    if (config?.params?.queued) return Promise.resolve({ data: queued });
    if (url.endsWith('saved_jobs')) return Promise.resolve({ data: jobs });
    if (url.endsWith('notifications/channels'))
      return Promise.resolve({
        data: [
          { name: '@me', type: 'email' },
          { name: 'Ops', type: 'teams' },
        ],
      });
    if (url.endsWith('playbooks')) return Promise.resolve({ data: playbooks });
    if (url.endsWith('runs/4')) return Promise.resolve({ data: finished });
    return Promise.resolve({ data: [] });
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <SavedJobsView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());
};

describe('SavedJobsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    queued = [];
    mocks.post.mockResolvedValue({ data: { return: [{ web1: true }] } });
  });

  it('runs a job only after confirmation', async () => {
    const user = userEvent.setup();
    await renderJobs([job]);
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(mocks.post).not.toHaveBeenCalled();
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Run' }));
    expect(mocks.post.mock.calls[0][1][0]).toMatchObject({ tgt: 'web*', fun: 'test.ping' });
  });

  it('offers changes only where they are allowed', async () => {
    await renderJobs([job]);
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('creates a job from a command line and explains mistakes', async () => {
    const user = userEvent.setup();
    await renderJobs([]);
    await user.click(screen.getByRole('button', { name: 'New job' }));
    await user.type(screen.getByLabelText(/Name/), 'Apply');
    await user.type(screen.getByLabelText(/Command/), 'salt web1');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByText('A function is required.')).toBeInTheDocument();
    expect(mocks.post).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText(/Command/), ' state.apply test=True');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/saved_jobs',
      expect.objectContaining({
        name: 'Apply',
        shared: false,
        teams: [],
        command: expect.objectContaining({ tgt: 'web1', kwargs: { test: true } }),
      })
    );
  });

  it('runs a playbook on the server and follows it', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({ data: { ...finished, state: 'starting', message: '' } });
    await renderJobs([playbookJob]);
    expect(await screen.findByText('Site, version 3, on db*')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Run' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/runs', { saved_job_id: 5, answers: {} });
    expect(await screen.findByText(finished.message, {}, { timeout: 3000 })).toBeInTheDocument();
  });

  it('tells that a run takes long to start, and follows it', async () => {
    const user = userEvent.setup();
    const message = 'Agartha looks for the job in Salt’s records.';
    mocks.post.mockResolvedValue({ data: { ...finished, state: 'starting', message } });
    await renderJobs([playbookJob]);
    await user.click(screen.getByRole('button', { name: 'Run' }));
    const jobs = mocks.get.getMockImplementation()!;
    let state = 'starting';
    mocks.get.mockImplementation((url: string, ...rest: unknown[]) =>
      /\/runs\/\d+$/.test(url) && state === 'starting'
        ? Promise.resolve({ data: { ...finished, state, message } })
        : jobs(url, ...rest)
    );
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Run' }));
    expect(await screen.findByText(message)).toBeInTheDocument();
    state = 'ended';
    expect(await screen.findByText(finished.message, {}, { timeout: 5000 })).toBeInTheDocument();
  });

  it('has the server run and follow a command that notifies someone', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({ data: { ...finished, state: 'starting', message: '' } });
    await renderJobs([{ ...job, notify: 'failure', channels: ['Ops'] }]);
    await user.click(screen.getByRole('button', { name: 'Run' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledExactlyOnceWith('/api/v1/runs', {
      saved_job_id: 3,
      answers: {},
    });
  });

  it('opens the runs of the job that a notification links to', async () => {
    await renderJobs([job, playbookJob], '/saved-jobs?runs=5');
    expect(await screen.findByRole('dialog', { name: /Update/ })).toBeInTheDocument();
  });

  it('follows a queued run until its result', async () => {
    const user = userEvent.setup();
    const waits = {
      ...finished,
      name: 'Update',
      state: 'queued',
      message: 'It waits until another run of the same job ends.',
      manageable: true,
    };
    mocks.post.mockResolvedValue({ data: waits });
    await renderJobs([{ ...job, overlap: 'queue' }]);
    await user.click(screen.getByRole('button', { name: 'Run' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/runs', { saved_job_id: 3, answers: {} });
    // By then it ended, as the server tells.
    expect(await screen.findByText(finished.message)).toBeInTheDocument();
  });

  it('lists what is queued', async () => {
    const user = userEvent.setup();
    queued = [
      {
        ...finished,
        name: 'Displays',
        state: 'queued',
        message: 'It waits for the runner a, which is busy with other playbooks.',
        started_by: 'me',
        manageable: true,
        created_at: '2026-12-31T10:00:00Z',
      },
    ];
    await renderJobs([job]);
    expect(await screen.findByText(/It waits for the runner a/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancel Displays' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/runs/4/stop');
  });

  it('notifies nobody by default, and asks for a channel otherwise', async () => {
    const user = userEvent.setup();
    await renderJobs([]);
    await user.click(screen.getByRole('button', { name: 'New job' }));
    await user.type(screen.getByLabelText(/Name/), 'Apply');
    await user.type(screen.getByLabelText(/Command/), 'salt web1 state.apply');
    expect(screen.getByRole('combobox', { name: /Notify/ })).toHaveTextContent('Nobody');
    expect(screen.getByRole('combobox', { name: /If another run/ })).toHaveTextContent(
      'Start it anyway'
    );
    await user.click(screen.getByRole('combobox', { name: /Notify/ }));
    await user.click(screen.getByRole('option', { name: 'After every run' }));
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.click(await screen.findByRole('combobox', { name: /Send to/ }));
    await user.click(screen.getByRole('option', { name: 'Email address of whoever runs it' }));
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post.mock.calls[0][1]).toMatchObject({
      notify: 'always',
      channels: ['@me'],
      overlap: 'allow',
    });
  });

  it('copies a shared playbook run with its version', async () => {
    const user = userEvent.setup();
    await renderJobs([playbookJob]);
    expect(screen.queryByRole('button', { name: 'Schedule…' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Copy' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post.mock.calls[0][1]).toMatchObject({
      name: 'Update copy',
      shared: false,
      teams: [],
      playbook: playbookJob.playbook,
    });
  });
});
