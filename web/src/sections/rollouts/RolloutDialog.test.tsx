import userEvent from '@testing-library/user-event';
import { it, vi, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';

import RolloutDialog from './RolloutDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const job = (id: number, name: string): SavedJob => ({
  id,
  name,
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
  steps: [],
  survey: [],
  shared: false,
  teams: [],
  owner: 'ann',
  editable: true,
  manageable: true,
  edited_by: '',
  created_at: '',
  updated_at: '',
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.get.mockImplementation(async (url: string) => ({
    data: url.endsWith('/saved_jobs') ? [job(1, 'Update'), job(2, 'Roll back')] : [],
  }));
  mocks.post.mockResolvedValue({ data: {} });
});

it('builds a branch in the graph', async () => {
  const user = userEvent.setup();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RolloutDialog onClose={vi.fn()} />
    </QueryClientProvider>
  );
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'Safe update');
  const choose = async (name: string) => {
    await user.click(screen.getByRole('combobox', { name: /Saved job/ }));
    await user.click(await screen.findByRole('option', { name }));
  };
  await choose('Update');
  // A third step that runs if the first one fails.
  screen.getByRole('button', { name: 'Add or connect after step 1' }).focus();
  await user.keyboard('{Enter}');
  await user.click(await screen.findByRole('menuitem', { name: 'if it fails' }));
  expect(screen.getByRole('group', { name: 'Step 3' })).toBeInTheDocument();
  await choose('Roll back');
  await user.click(screen.getByRole('button', { name: /^Step 2: Choose a job/ }));
  await choose('Update');
  // The link from step 1 to step 2 then runs in any case.
  screen.getByRole('button', { name: 'Step 1 to step 2, if it succeeds' }).focus();
  await user.keyboard('{Enter}');
  await user.click(await screen.findByRole('menuitem', { name: 'in any case' }));
  expect(screen.getByRole('button', { name: 'Step 1 to step 2, in any case' })).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  const { steps } = mocks.post.mock.calls[0]?.[1] as { steps: object[] };
  expect(steps).toMatchObject([
    { job_id: 1, after: null },
    { job_id: 1, after: [{ step: 0, when: 'always' }] },
    { job_id: 2, after: [{ step: 0, when: 'failure' }] },
  ]);
});

it('asks for someone else’s approval, and warns if only superusers could give it', async () => {
  const user = userEvent.setup();
  const rollout = {
    ...job(3, 'Safe update'),
    steps: [
      { job_id: 1, answers: {}, tgt: '', tgtType: 'glob', wait: 0, time_limit: 60 },
      { job_id: 2, answers: {}, tgt: '', tgtType: 'glob', wait: 0, time_limit: 60, approval: true },
    ],
  };
  mocks.put.mockResolvedValue({ data: {} });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RolloutDialog job={rollout} onClose={vi.fn()} />
    </QueryClientProvider>
  );
  await user.click(await screen.findByRole('button', { name: /^Step 2: Roll back/ }));
  const option = screen.getByRole('checkbox', { name: /^Someone other than whoever started/ });
  expect(option).not.toBeChecked();
  expect(screen.queryByText(/only other superusers can approve/)).not.toBeInTheDocument();
  await user.click(option);
  expect(screen.getByText(/only other superusers can approve/)).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.put).toHaveBeenCalled());
  const { steps } = mocks.put.mock.calls[0]?.[1] as { steps: object[] };
  expect(steps).toMatchObject([
    { approval: false, approval_by_other: false },
    { approval: true, approval_by_other: true },
  ]);
});
