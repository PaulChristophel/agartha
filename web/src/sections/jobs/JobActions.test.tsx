import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import JobActions from './JobActions.tsx';

const mocks = vi.hoisted(() => ({ start: vi.fn() }));
vi.mock('../playbooks/salt.ts', () => ({ start: mocks.start }));

const row = (id: string, success: boolean) => ({ id, success, return: {} }) as never;

it.each([
  ['Retry on 1 failed', 'b'],
  ['Retry on all 2', 'b,c'],
])('asks which minions to retry, and then starts the same command: %s', async (choice, tgt) => {
  mocks.start.mockResolvedValue({ jid: 'new-job', minions: ['b'] });
  const job: JobDetails = {
    jid: 'old-job',
    load: {
      fun: 'state.apply',
      tgt: 'web*',
      tgt_type: 'glob',
      arg: ['nginx', { test: true, __kwarg__: true }],
    },
    returns: [row('a', true), row('b', false)],
    targets: ['a', 'b', 'c'],
    targeted_count: 3,
    returned_count: 2,
    successful_count: 1,
    failed_count: 1,
    pending_count: 1,
    started_at: null,
    last_return_at: null,
  };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/job/old-job']}>
        <Routes>
          <Route path="/job/old-job" element={<JobActions job={job} />} />
          <Route path="/job/new-job" element={<p>New job</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
  mocks.start.mockClear();
  await userEvent.click(
    screen.getByRole('button', { name: 'Retry on 1 failed and 1 without a return…' })
  );
  expect(mocks.start).not.toHaveBeenCalled();
  expect(screen.getByText(/may be offline, or still running this job/)).toBeVisible();
  await userEvent.click(screen.getByRole('button', { name: choice }));
  await waitFor(() => expect(screen.getByText('New job')).toBeInTheDocument());
  expect(mocks.start).toHaveBeenCalledWith(
    expect.objectContaining({
      fun: 'state.apply',
      tgt,
      tgtType: 'list',
      args: ['nginx'],
      kwargs: { test: true },
    })
  );
});

it('opens the Run page to retry a job of salt-ssh', () => {
  const job = {
    jid: '1',
    salt_ssh: true,
    load: { fun: 'state.apply', tgt: 'pi*', tgt_type: 'glob', arg: ['web'] },
    returns: [row('pi1', true), row('pi2', false)],
    targets: null,
  } as unknown as JobDetails;
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <JobActions job={job} />
      </MemoryRouter>
    </QueryClientProvider>
  );
  const retry = screen.getByRole('link', { name: 'Retry on 1 failed…' }).getAttribute('href');
  expect(Object.fromEntries(new URLSearchParams(retry?.split('?')[1]))).toMatchObject({
    client: 'ssh',
    tgt: 'pi2',
    tgt_type: 'list',
    fun: 'state.apply',
    args: 'web',
  });
  const again = screen.getByRole('link', { name: 'Run again…' }).getAttribute('href');
  expect(again).toContain('client=ssh&tgt=pi*');
});
