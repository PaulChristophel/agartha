import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { render, screen, cleanup } from '@testing-library/react';
import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';
import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import RunPlaybook from './RunPlaybook.tsx';

const mocks = vi.hoisted(() => ({
  access: undefined as { master_commands: boolean } | undefined,
  startRun: vi.fn(),
  credentialsOn: false,
  inventories: [] as object[],
}));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => mocks.access }));
vi.mock('src/api/preferences.ts', () => ({
  usePreferences: () => ({ target: 'web1', target_type: 'glob' }),
}));
vi.mock('src/hooks/runs/useRuns.ts', () => ({ startRun: mocks.startRun }));
vi.mock('src/hooks/inventories/useInventories.ts', async (original) => ({
  ...(await original<object>()),
  useInventories: () => ({ data: mocks.inventories, isPending: false }),
}));
vi.mock('./CapableMinions.tsx', () => ({ default: () => null }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: mocks.credentialsOn }),
  useCredentials: () => ({
    data: [{ id: 3, name: 'DB password', kind: 'secret_variables', variables: ['db_pw'] }],
  }),
  credentialKind: ({ kind }: { kind: string }) => kind,
  isSecretStore: () => false,
}));
vi.mock('../run/PillarEditor.tsx', () => ({ default: () => null }));

const playbook = {
  id: 12,
  name: 'Test',
  owner: 'someone',
  content_version: 1,
  groups: [],
  requirements: [],
  warnings: [],
} as unknown as PlaybookDetail;
const show = (saved?: SavedJob) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <RunPlaybook playbook={playbook} disabled={false} saved={saved} />
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('RunPlaybook', () => {
  beforeEach(() => {
    mocks.startRun.mockResolvedValue({ id: 1, problems: [], message: '', jid: '' });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    mocks.credentialsOn = false;
    mocks.inventories = [];
  });

  it.each([undefined, { master_commands: false }])(
    'runs on the minions unless Salt allows commands on the master (%o)',
    async (access) => {
      mocks.access = access;
      show();
      expect(screen.queryByLabelText('Run Ansible')).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: 'Check' }));
      expect(mocks.startRun).toHaveBeenCalledOnce();
      expect(mocks.startRun.mock.calls[0][0].playbook.place).toBe('minions');
    }
  );

  it('runs from the master by default when the user may', async () => {
    mocks.access = { master_commands: true };
    show();
    expect(screen.getByLabelText('Run Ansible')).toHaveTextContent('From the Salt master');
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0]).toMatchObject({
      name: 'Test',
      playbook: { playbook_id: 12, version: 1, place: 'master', tgt: 'web1', check: true },
    });
    expect(screen.getByText(/someone wrote this playbook/)).toBeInTheDocument();
  });

  it('runs on devices from their runner without access to the master', async () => {
    mocks.access = { master_commands: false };
    mocks.inventories = [
      { id: 4, name: 'Web', tgt: 'web*', tgtType: 'glob' },
      { id: 5, name: 'Lobby', tgt: 'runner1', tgtType: 'devices', device_count: 2 },
    ];
    const user = userEvent.setup();
    show();
    await user.click(screen.getByLabelText('Run Ansible'));
    expect(screen.queryByRole('option', { name: 'From the Salt master' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: 'From a runner, on devices' }));
    // The target for minions is none for devices.
    expect(screen.getByRole('button', { name: 'Check' })).toBeDisabled();
    await user.click(screen.getByLabelText('Device list'));
    expect(screen.queryByRole('option', { name: 'Web' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: 'Lobby' }));
    expect(screen.getByText('2 devices, reached from runner1')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Limit'), 'pi1');
    await user.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook).toMatchObject({
      place: 'runner',
      tgt: '5',
      tgtType: 'inventory',
      groups: [],
      limit: 'pi1',
    });
  });

  it('leaves the groups of the inventory to the inventory', async () => {
    mocks.inventories = [
      {
        id: 4,
        name: 'Web',
        tgt: 'web*',
        tgtType: 'glob',
        ansible: { variables: { port: 80 }, groups: [{ name: 'web', minions: ['web1'] }] },
      },
    ];
    show({
      playbook: { place: 'minions', tgt: '4', tgtType: 'inventory', groups: ['web', 'blue'] },
    } as unknown as SavedJob);
    expect(screen.getByText(/sets the groups web and the variables port/)).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook.groups).toEqual(['blue']);
  });

  it('fills in a saved run', async () => {
    mocks.access = { master_commands: true };
    const saved = {
      playbook_id: 12,
      version: 0,
      place: 'master',
      tgt: 'db*',
      tgtType: 'pcre',
      groups: ['db'],
      variables: { a: '1', b: [2] },
      tags: 'x',
      skipTags: 'y',
      check: true,
      forks: 20,
      verbosity: 2,
    };
    show({ id: 5, playbook: saved } as unknown as SavedJob);
    expect(screen.queryByLabelText('Credentials')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook).toEqual({
      ...saved,
      version: 1,
      limit: '',
      diff: false,
      forks: 20,
      verbosity: 2,
      restart_silent: false,
      ssh_fallback: false,
      environment: '',
      credentials: [],
    });
  });

  it('leaves the options for the master out of runs on minions', async () => {
    mocks.access = { master_commands: true };
    show({
      id: 5,
      playbook: { playbook_id: 12, place: 'master', tgt: 'web*', forks: 20, verbosity: 2 },
    } as unknown as SavedJob);
    await userEvent.clear(screen.getByLabelText('Forks'));
    await userEvent.type(screen.getByLabelText('Forks'), '101');
    expect(screen.getByRole('button', { name: 'Check' })).toBeDisabled();
    await userEvent.click(screen.getByLabelText('Run Ansible'));
    await userEvent.click(screen.getByRole('option', { name: 'On each minion' }));
    await userEvent.click(screen.getByRole('checkbox', { name: /Check only/ }));
    await userEvent.click(screen.getByRole('checkbox', { name: /Show what changed/ }));
    await userEvent.click(screen.getByRole('checkbox', { name: /Check only/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook).toMatchObject({
      diff: true,
      forks: 0,
      verbosity: 0,
    });
  });

  it('offers what to do about minions that don’t answer where it is possible', async () => {
    mocks.access = { master_commands: true };
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole('checkbox', { name: /Restart them with salt-ssh/ }));
    await user.click(screen.getByRole('checkbox', { name: /Reach them over SSH/ }));
    await user.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook).toMatchObject({
      restart_silent: true,
      ssh_fallback: true,
    });
    await user.click(screen.getByLabelText('Run Ansible'));
    await user.click(screen.getByRole('option', { name: 'On each minion' }));
    expect(screen.queryByRole('checkbox', { name: /Reach them over SSH/ })).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[1][0].playbook).toMatchObject({
      restart_silent: true,
      ssh_fallback: false,
    });
  });

  it('keeps the credentials of a saved run', async () => {
    mocks.credentialsOn = true;
    show({
      id: 5,
      playbook: { playbook_id: 12, place: 'minions', tgt: 'web*', credentials: [3] },
    } as unknown as SavedJob);
    expect(screen.getByText('DB password')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(mocks.startRun.mock.calls[0][0].playbook.credentials).toEqual([3]);
  });
});
