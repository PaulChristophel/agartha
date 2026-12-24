import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import JobDetailsPanel from './JobDetailsPanel.tsx';

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: api,
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));

const load = {
  fun: 'cmd.run_all',
  tgt: ['runner1'],
  tgt_type: 'list',
  arg: ['# Agartha playbook 12 version 3 run ab12\nexec', { __kwarg__: true, stdin: '{}' }],
};
const playbook = { playbook_id: 12, version: 3, place: 'runner', tgt: '5', tgtType: 'inventory' };
const stats = { pi1: { ok: 1 }, pi2: { unreachable: 1 } };

let returned: { id: string; fun: string; success: boolean; return: unknown }[] = [];
const show = () => {
  api.get.mockImplementation(async (url: string, options?: { params?: { tag?: string } }) => {
    if (url === '/api/v1/runs') return { data: [{ name: 'Lobby', playbook }] };
    if (options?.params?.tag === 'agartha/playbook/ab12') {
      const data = { id: 'runner1', data: { tasks: 2, lines: ['changed: [pi1]'] } };
      return { data: { results: [{ data, alter_time: new Date().toISOString() }] } };
    }
    if (url === '/api/v1/salt_return/2026/runner1') return { data: returned[0] };
    return {
      data: {
        jid: '2026',
        load,
        returns: returned.map((row) => ({ ...row, return: null })),
        targets: ['runner1'],
        targeted_count: 1,
        returned_count: returned.length,
        successful_count: 0,
        failed_count: returned.length,
        pending_count: 1 - returned.length,
        started_at: new Date().toISOString(),
        last_return_at: null,
      },
    };
  });
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <JobDetailsPanel jid="2026" />
      </QueryClientProvider>
    </MemoryRouter>
  );
};

describe('a job on a runner', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    returned = [];
  });

  it('shows its progress and can be stopped', async () => {
    const user = userEvent.setup();
    api.post.mockResolvedValue({ data: { stopping: true } });
    show();
    expect(await screen.findByText('changed: [pi1]')).toBeInTheDocument();
    // Salt would only kill it, and doesn’t know its credentials.
    expect(screen.queryByRole('button', { name: 'Stop…' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Run again…' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Stop' }));
    await user.click(await screen.findByRole('button', { name: 'Stop' }));
    expect(api.post).toHaveBeenCalledWith('/api/v1/runs/runner/runner1/ab12/stop');
  });

  it('retries on the devices that failed', async () => {
    const user = userEvent.setup();
    const stdout = JSON.stringify({ plays: [], stats });
    returned = [
      {
        id: 'runner1',
        fun: 'cmd.run_all',
        success: false,
        return: { retcode: 4, stdout, stderr: '' },
      },
    ];
    api.post.mockResolvedValue({ data: { id: 1, jid: '2027', state: 'running', problems: [] } });
    show();
    await user.click(await screen.findByRole('button', { name: 'Retry on 1 failed…' }));
    await user.click(await screen.findByRole('button', { name: 'Retry' }));
    expect(api.post).toHaveBeenCalledWith('/api/v1/runs', {
      name: 'Lobby',
      playbook: { ...playbook, limit: 'pi2' },
    });
  });
});
