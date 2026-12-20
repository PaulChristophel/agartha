import userEvent from '@testing-library/user-event';
import { render, screen, cleanup } from '@testing-library/react';
import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import RunPlaybook from './RunPlaybook.tsx';

const mocks = vi.hoisted(() => ({
  access: undefined as { master_commands: boolean } | undefined,
  onMinions: vi.fn(),
  onMaster: vi.fn(),
}));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => mocks.access }));
vi.mock('src/api/preferences.ts', () => ({
  usePreferences: () => ({ target: 'web1', target_type: 'glob' }),
}));
vi.mock('./runPlaybook.ts', () => ({ runPlaybook: mocks.onMinions }));
vi.mock('./masterPlaybook.ts', () => ({ runFromMaster: mocks.onMaster }));
vi.mock('./CapableMinions.tsx', () => ({ default: () => null }));
vi.mock('../run/PillarEditor.tsx', () => ({ default: () => null }));

const playbook = {
  name: 'Test',
  owner: 'someone',
  content_version: 1,
  groups: [],
  requirements: [],
  warnings: [],
} as unknown as PlaybookDetail;
const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RunPlaybook playbook={playbook} disabled={false} />
    </QueryClientProvider>
  );

describe('RunPlaybook', () => {
  beforeEach(() => {
    mocks.onMinions.mockResolvedValue({ problems: [] });
    mocks.onMaster.mockResolvedValue({ problems: [] });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it.each([undefined, { master_commands: false }])(
    'runs on the minions unless Salt allows commands on the master (%o)',
    async (access) => {
      mocks.access = access;
      show();
      expect(screen.queryByLabelText('Run Ansible')).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: 'Check' }));
      expect(mocks.onMinions).toHaveBeenCalledOnce();
      expect(mocks.onMaster).not.toHaveBeenCalled();
    }
  );

  it('runs from the master when the user may and chooses it', async () => {
    mocks.access = { master_commands: true };
    show();
    await userEvent.click(screen.getByLabelText('Run Ansible'));
    await userEvent.click(screen.getByRole('option', { name: 'From the Salt master' }));
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.onMaster).toHaveBeenCalledOnce();
    expect(mocks.onMinions).not.toHaveBeenCalled();
    expect(screen.getByText(/someone wrote this playbook/)).toBeInTheDocument();
  });
});
