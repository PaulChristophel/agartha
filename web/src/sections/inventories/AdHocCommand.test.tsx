import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, describe } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import AdHocCommand from './AdHocCommand.tsx';

const mocks = vi.hoisted(() => ({ startAdHoc: vi.fn() }));
vi.mock('src/hooks/runs/useRuns.ts', () => ({ startAdHoc: mocks.startAdHoc }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: false }),
  useCredentials: () => ({ data: [] }),
}));
vi.mock('../playbooks/RunOutcome.tsx', () => ({
  default: ({ run }: { run?: { jid: string } }) => (run ? <div>Job {run.jid}</div> : null),
}));

describe('AdHocCommand', () => {
  it('runs a module on the devices', async () => {
    const user = userEvent.setup();
    mocks.startAdHoc.mockResolvedValue({ id: 3, jid: '20261222', problems: [], message: '' });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <AdHocCommand inventory={5} runner="runner1" />
        </MemoryRouter>
      </QueryClientProvider>
    );
    await user.type(screen.getByLabelText('Arguments'), 'uptime');
    await user.type(screen.getByLabelText('Limit'), 'displays');
    await user.type(screen.getByLabelText('Ansible environment'), '2.16');
    await user.click(screen.getByLabelText('As root (become)'));
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(mocks.startAdHoc).toHaveBeenCalledWith({
      inventory_id: 5,
      module: 'ansible.builtin.shell',
      args: 'uptime',
      limit: 'displays',
      environment: '2.16',
      become: true,
      check: false,
      credentials: [],
    });
    expect(await screen.findByText('Job 20261222')).toBeInTheDocument();
  });

  it('refuses a module name that Ansible wouldn’t accept', async () => {
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <AdHocCommand inventory={5} runner="runner1" />
        </MemoryRouter>
      </QueryClientProvider>
    );
    await user.clear(screen.getByLabelText('Module'));
    await user.type(screen.getByLabelText('Module'), 'shell; rm');
    expect(screen.getByRole('button', { name: 'Run' })).toBeDisabled();
  });
});
