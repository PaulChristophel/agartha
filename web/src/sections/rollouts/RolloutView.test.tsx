import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import RolloutView from './RolloutView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));

vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const command = {
  client: 'local',
  tgt: 'web*',
  tgtType: 'glob',
  fun: 'test.ping',
  args: [],
  kwargs: {},
};
const done = {
  id: 8,
  state: 'succeeded',
  jid: '20261220000000000001',
  message: '',
  problems: [],
  created_at: '2026-12-20T10:00:00Z',
  finished_at: '2026-12-20T10:01:00Z',
};
const step = {
  name: 'Canary',
  command,
  playbook: null,
  wait: 0,
  time_limit: 60,
  run: done,
  state: 'succeeded',
};

const show = (rollout: object) => {
  mocks.get.mockResolvedValue({
    data: {
      id: 7,
      name: 'Update web',
      message: '',
      manageable: true,
      created_at: '2026-12-20T10:00:00Z',
      finished_at: null,
      ...rollout,
    },
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/rollout/7']}>
        <Routes>
          <Route path="/rollout/:id" element={<RolloutView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
};

describe('RolloutView', () => {
  beforeEach(() => vi.clearAllMocks());

  it('tells that a step takes long to start, without an error', async () => {
    const message = 'Agartha looks for the job in Salt’s records.';
    const run = { ...done, state: 'starting', jid: '', message, finished_at: null };
    show({ state: 'running', steps: [{ ...step, state: 'starting', run }] });
    expect((await screen.findByText(message)).closest('[role="alert"]')).toHaveClass(
      'MuiAlert-colorInfo'
    );
  });

  it('shows the steps and stops the rest', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({ data: { stopping: true } });
    show({
      state: 'running',
      steps: [
        step,
        {
          ...step,
          name: 'Everything',
          wait: 90,
          run: null,
          state: 'waiting',
          due: '2026-12-20T11:31:00Z',
        },
      ],
    });

    const [first, second] = await screen.findAllByRole('listitem');
    expect(within(first).getByText('Successful')).toBeVisible();
    expect(within(first).getByRole('link')).toHaveAttribute('href', '/job/20261220000000000001');
    expect(within(second).getByText('Waiting')).toBeVisible();
    expect(within(second).getByText(/^Starts at/)).toBeVisible();

    await user.click(screen.getByRole('button', { name: 'Stop' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Stop' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalledWith('/api/v1/runs/7/stop'));
  });

  it('tells which steps didn’t run', async () => {
    show({
      state: 'failed',
      message: 'Step 1 of 2, Canary, failed.',
      steps: [
        {
          ...step,
          state: 'failed',
          run: { ...done, state: 'failed', problems: [{ minion: 'web1', message: 'Down.' }] },
        },
        { ...step, name: 'Everything', run: null, state: 'skipped' },
      ],
    });
    expect(await screen.findByText('web1: Down.')).toBeVisible();
    expect(screen.getByText('Didn’t run')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Stop' })).not.toBeInTheDocument();
  });

  it('shows branches and passed values', async () => {
    const after = (when: string) => [{ step: 0, when }];
    show({
      state: 'running',
      steps: [
        step,
        {
          ...step,
          name: 'Test',
          after: after('success'),
          state: 'running',
          run: { ...done, state: 'running', finished_at: null, received: { version: '1.2' } },
        },
        { ...step, name: 'Roll back', after: after('failure'), state: 'skipped', run: null },
        {
          ...step,
          name: 'Announce',
          after: [{ step: 1, when: 'always' }],
          state: 'waiting',
          run: null,
        },
      ],
    });
    expect(await screen.findByRole('img', { name: 'The order of the steps' })).toBeVisible();
    expect(screen.getByText('From earlier steps: version = 1.2')).toBeVisible();
    expect(screen.getByText('Didn’t run')).toBeVisible();
    expect(screen.getByText('Starts after step 2 ends')).toBeVisible();
  });

  it('asks for an approval', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({});
    show({
      state: 'running',
      waiting_since: '2026-12-20T10:01:00Z',
      approvals: [],
      trigger: { branch: 'main', repository: 'team/app', commit: '0123456789abcdef' },
      steps: [
        step,
        {
          ...step,
          name: 'Everything',
          approval: true,
          approvable: true,
          run: null,
          state: 'approval',
        },
      ],
    });
    const [, second] = await screen.findAllByRole('listitem');
    expect(within(second).getByText('Needs approval')).toBeVisible();
    expect(screen.getByText(/after push to main of team\/app, commit 01234567$/)).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Approve step 2' }));
    await waitFor(() =>
      expect(mocks.post).toHaveBeenCalledWith('/api/v1/runs/7/approve', { step: 1 })
    );
  });

  it.each([
    [null, /because you started the rollout and the step needs someone else’s approval/],
    [3, /because your schedule started the rollout/],
  ])('tells who started a rollout why they can’t approve it', async (schedule_id, reason) => {
    show({
      state: 'running',
      schedule_id,
      started_by: 'ann',
      waiting_since: '2026-12-20T10:01:00Z',
      steps: [
        step,
        {
          ...step,
          name: 'Everything',
          approval: true,
          approval_by_other: true,
          approvable: false,
          run: null,
          state: 'approval',
        },
      ],
    });
    expect(await screen.findByText(reason)).toBeVisible();
    expect(screen.queryByRole('button', { name: /Approve/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Stop' })).toBeEnabled();
  });

  it('only shows a rollout to whoever may not approve it', async () => {
    show({
      state: 'running',
      manageable: false,
      started_by: 'ann',
      waiting_since: '2026-12-20T10:01:00Z',
      steps: [step, { ...step, name: 'Everything', approval: true, run: null, state: 'approval' }],
    });
    expect(await screen.findByText(/ann can approve it/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Stop' })).not.toBeInTheDocument();
  });
});
