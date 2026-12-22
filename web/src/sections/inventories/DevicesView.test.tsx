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
    session.authUser.is_superuser = false;
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.startsWith('/api/v1/inventories/') ? stored : { enabled: false },
    }));
    mocks.post.mockResolvedValue({ data: stored });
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

  it('hides the salt-ssh switch from others', async () => {
    show('5');
    expect(await screen.findByDisplayValue('Lobby')).toBeInTheDocument();
    expect(screen.queryByRole('switch', { name: 'Offer to salt-ssh' })).toBeNull();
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
});
