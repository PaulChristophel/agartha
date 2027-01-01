import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import DevicesView from './DevicesView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), test: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
const session = vi.hoisted(() => ({ authUser: { username: 'me', is_superuser: false } }));
vi.mock('src/api/session.ts', () => ({ useSession: () => session }));
vi.mock('src/hooks/runs/useRuns.ts', () => ({ testDevices: mocks.test }));
vi.mock('../playbooks/CapableMinions.tsx', () => ({ default: () => null }));
vi.mock('../teams/SharingFields.tsx', () => ({ default: () => null }));
vi.mock('../run/PillarEditor.tsx', () => ({ default: () => null }));

const stored = {
  id: 5,
  name: 'Lobby',
  description: '',
  tgt: 'runner1',
  tgtType: 'devices',
  devices: { devices: [{ name: 'pi1', address: '192.0.2.1' }] },
  shared: false,
  teams: [],
  owner: 'me',
  editable: true,
  manageable: true,
  edited_by: '',
};
const recap = { host: 'pi1', minion: 'runner1', ok: 5, changed: 1, failures: 0, unreachable: 0 };
let statuses: unknown[] = [];
const show = (id: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[`/devices/${id}`]}>
        <Routes>
          <Route path="/devices/:id" element={<DevicesView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('DevicesView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    statuses = [];
    session.authUser.is_superuser = false;
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/statuses')
        ? statuses
        : url === '/api/v1/inventories'
          ? [{ ...stored, id: 5, name: 'Lobby' }]
          : url.startsWith('/api/v1/inventories/')
            ? stored
            : { enabled: false },
    }));
    mocks.post.mockImplementation(async (url: string) => ({
      data: url.endsWith('/smart')
        ? {
            devices: { devices: [{ name: 'pi1', address: '192.0.2.1', groups: ['list_lobby'] }] },
            sources: { pi1: 5 },
            warnings: ['pi1 is in more than one list; the one in list 5 counts.'],
          }
        : stored,
    }));
    mocks.put.mockResolvedValue({ data: stored });
  });

  it('stores devices that are typed in', async () => {
    const user = userEvent.setup();
    show('new');
    await user.type(screen.getByLabelText(/^Name/), 'Lobby');
    await user.type(screen.getByLabelText(/^Runner/), 'runner1');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Add device' }));
    const dialog = screen.getByRole('dialog');
    await user.type(dialog.querySelectorAll('input')[0], 'pi1');
    await user.type(screen.getByLabelText('Address'), '192.0.2.1');
    await user.type(screen.getByLabelText('Port'), '2222');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    await user.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    const [url, input] = mocks.post.mock.calls[0];
    expect(url).toBe('/api/v1/inventories');
    expect(input).toMatchObject({ name: 'Lobby', tgt: 'runner1', tgtType: 'devices' });
    expect(input.devices.devices).toEqual([
      { name: 'pi1', address: '192.0.2.1', port: 2222, user: '', groups: [], variables: {} },
    ]);
  });

  it('lets superusers offer the list to salt-ssh', async () => {
    const user = userEvent.setup();
    session.authUser.is_superuser = true;
    show('5');
    await user.click(await screen.findByRole('switch', { name: 'Offer to salt-ssh' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.put).toHaveBeenCalled());
    expect(mocks.put.mock.calls[0][1]).toMatchObject({ saltSsh: true, name: 'Lobby' });
  });

  it('limits how many playbooks the runner works on', async () => {
    const user = userEvent.setup();
    show('5');
    const limit = await screen.findByLabelText('Playbooks at once');
    expect(limit).toHaveValue('');
    await user.type(limit, 'two');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.clear(limit);
    await user.type(limit, '2');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.put).toHaveBeenCalled());
    expect(mocks.put.mock.calls[0][1]).toMatchObject({ max_runs: 2, name: 'Lobby' });
  });

  it('hides the salt-ssh switch from others', async () => {
    show('5');
    expect(await screen.findByDisplayValue('Lobby')).toBeInTheDocument();
    expect(screen.queryByRole('switch', { name: 'Offer to salt-ssh' })).toBeNull();
    expect(screen.queryByRole('link', { name: /salt-ssh/ })).toBeNull();
  });

  it('shows others that the list is offered to salt-ssh', async () => {
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.startsWith('/api/v1/inventories/')
        ? { ...stored, saltSsh: true, editable: false, manageable: false }
        : { enabled: false },
    }));
    show('5');
    const offered = await screen.findByRole('switch', { name: 'Offer to salt-ssh' });
    expect(offered).toBeChecked();
    expect(offered).toBeDisabled();
    const link = screen.getByRole('link', { name: 'Run with salt-ssh (1)…' });
    expect(link).toHaveAttribute('href', '/run?client=ssh&tgt=pi1&tgt_type=list');
  });

  it('trusts the keys that a test found', async () => {
    const key = 'ssh-ed25519 AAAA';
    const hosts = { pi1: { unreachable: true, msg: 'Host key checking is enabled' } };
    const output = JSON.stringify({ plays: [{ tasks: [{ hosts }] }], stats: {} });
    mocks.test.mockResolvedValue({
      retcode: 0,
      stdout: JSON.stringify({ keys: { pi1: [key] }, output }),
    });
    const user = userEvent.setup();
    show('5');
    await user.click(await screen.findByRole('button', { name: 'Test connection' }));
    expect(await screen.findByText('Trust the key first.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Trust this key' }));
    await waitFor(() => expect(mocks.put).toHaveBeenCalled());
    expect(mocks.put.mock.calls[0][1].devices.devices[0].host_keys).toEqual([key]);
  });

  it('shows how the last playbook went on a device, and its facts', async () => {
    const user = userEvent.setup();
    statuses = [
      {
        host: 'pi1',
        run_id: 9,
        run_name: 'Update displays',
        recap: { ...recap, skipped: 0, rescued: 0, ignored: 0 },
        facts: {
          ansible_distribution: 'Debian',
          ansible_distribution_version: '13',
          ansible_architecture: 'aarch64',
          ansible_memtotal_mb: 3906,
        },
        facts_at: '2026-12-22T10:00:00Z',
        updated_at: '2026-12-22T10:00:00Z',
      },
    ];
    show('5');
    await user.click(await screen.findByRole('button', { name: 'Status of pi1' }));
    expect(screen.getByText(/Last playbook: Update displays/)).toBeInTheDocument();
    expect(screen.getByText('Debian 13')).toBeInTheDocument();
    expect(screen.getByText('3906 MB')).toBeInTheDocument();
    expect(mocks.get).toHaveBeenCalledWith('/api/v1/inventories/5/statuses', expect.anything());
  });

  it('stores a smart list with its filter instead of devices', async () => {
    const user = userEvent.setup();
    show('new');
    await user.type(screen.getByLabelText(/^Name/), 'Pis');
    await user.type(screen.getByLabelText(/^Runner/), 'runner1');
    await user.click(screen.getByRole('button', { name: 'Chosen from other lists' }));
    await user.type(screen.getByLabelText('Names'), 'pi*');
    await user.type(screen.getByLabelText('Variables'), 'site = lobby');
    expect(await screen.findByText(/more than one list/)).toBeInTheDocument();
    expect(screen.getByText('list_lobby')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save' }));
    const saved = mocks.post.mock.calls.find(([url]) => url === '/api/v1/inventories');
    expect(saved?.[1]).toMatchObject({
      name: 'Pis',
      tgt: 'runner1',
      tgtType: 'devices',
      saltSsh: false,
      smart: { names: ['pi*'], variables: [{ key: 'site', value: 'lobby' }], sources: [] },
    });
    expect(saved?.[1]).not.toHaveProperty('devices');
  });
});
