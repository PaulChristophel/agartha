import userEvent from '@testing-library/user-event';
import { it, vi, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import RolloutDialog from './RolloutDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const job = (id: number, name: string) => ({
  id,
  name,
  description: '',
  command: {
    client: 'local',
    tgt: 'web*',
    tgtType: 'glob',
    fun: 'test.ping',
    args: [],
    kwargs: {},
  },
  playbook: null,
  steps: null,
  survey: [],
  shared: false,
  teams: [],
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
