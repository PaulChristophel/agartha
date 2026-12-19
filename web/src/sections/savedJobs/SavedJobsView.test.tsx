import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import SavedJobsView from './SavedJobsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));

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
  shared: true,
  owner: 'someone',
  editable: false,
};

const renderJobs = async (jobs: object[]) => {
  mocks.get.mockResolvedValue({ data: jobs });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <SavedJobsView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());
};

describe('SavedJobsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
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
        command: expect.objectContaining({ tgt: 'web1', kwargs: { test: true } }),
      })
    );
  });
});
