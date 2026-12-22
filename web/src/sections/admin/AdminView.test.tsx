import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import AdminView from './AdminView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { username: 'root', is_superuser: true } }),
}));

const user = (id: number, username: string, superuser: boolean) => ({
  id,
  username,
  name: '',
  email: `${username}@example.org`,
  is_superuser: superuser,
  is_active: true,
  last_login: null,
  date_joined: '2026-01-01T00:00:00Z',
  teams: 0,
});

const setting = (key: string, more: object) => ({
  key,
  env: `AGARTHA_${key.toUpperCase().replaceAll('.', '_')}`,
  value: '',
  source: 'default',
  secret: false,
  set: false,
  editable: false,
  stored: false,
  ...more,
});

const settings = [
  setting('db.password', { source: 'environment', secret: true, set: true }),
  setting('api_tokens.max_days', { value: '365', editable: true }),
  setting('api_tokens.default_days', {
    value: '30',
    editable: true,
    source: 'file',
    locked: 'file',
  }),
  setting('notifications.channels', {
    editable: true,
    secret: true,
    set: true,
    source: 'database',
    stored: true,
    channels: [{ name: 'ops', type: 'teams', to: [], has_url: true }],
  }),
];

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminView />
    </QueryClientProvider>
  );

describe('AdminView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/users') ? [user(1, 'root', true), user(2, 'ann', false)] : settings,
    }));
    mocks.put.mockResolvedValue({ data: user(2, 'ann', true) });
  });

  it('makes someone a superuser after asking', async () => {
    const actor = userEvent.setup();
    show();
    await actor.click(await screen.findByRole('switch', { name: 'ann is a superuser' }));
    expect(mocks.put).not.toHaveBeenCalled();
    await actor.click(screen.getByRole('button', { name: 'Change' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/users/2', { is_superuser: true })
    );
  });

  it('doesn’t let you change yourself', async () => {
    show();
    expect(await screen.findByRole('switch', { name: 'root is a superuser' })).toBeDisabled();
    expect(screen.getByRole('switch', { name: 'root may sign in' })).toBeDisabled();
  });

  it('shows whether secrets are set, not their values', async () => {
    const actor = userEvent.setup();
    show();
    await actor.click(screen.getByRole('tab', { name: 'Settings' }));
    expect(await screen.findByText('db.password')).toBeInTheDocument();
    expect(screen.getByText('Set')).toBeInTheDocument();
    expect(screen.getByText('Environment')).toBeInTheDocument();
  });

  it('changes an editable setting', async () => {
    const actor = userEvent.setup();
    mocks.put.mockResolvedValue({ data: settings });
    show();
    await actor.click(screen.getByRole('tab', { name: 'Settings' }));
    await actor.click(await screen.findByRole('button', { name: 'Change api_tokens.max_days' }));
    const field = screen.getByLabelText('Value');
    await actor.clear(field);
    await actor.type(field, '90');
    await actor.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/settings/api_tokens.max_days', {
        value: 90,
      })
    );
  });

  it('doesn’t offer to change what the configuration fixes', async () => {
    const actor = userEvent.setup();
    show();
    await actor.click(screen.getByRole('tab', { name: 'Settings' }));
    expect(await screen.findByLabelText('api_tokens.default_days is locked')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Change api_tokens.default_days' })
    ).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Change db.password' })).not.toBeInTheDocument();
  });

  it('keeps the addresses of channels that it can’t show', async () => {
    const actor = userEvent.setup();
    mocks.put.mockResolvedValue({ data: settings });
    show();
    await actor.click(screen.getByRole('tab', { name: 'Settings' }));
    expect(await screen.findByText('ops (teams)')).toBeInTheDocument();
    await actor.click(screen.getByRole('button', { name: 'Change notifications.channels' }));
    await actor.click(screen.getByRole('button', { name: 'Add channel' }));
    const names = screen.getAllByLabelText('Name');
    await actor.type(names[1], 'dev');
    await actor.type(screen.getAllByLabelText('Address')[1], 'https://hooks.example.org/dev');
    await actor.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/settings/notifications.channels', {
        value: [
          { name: 'ops', type: 'teams', to: [], url: '' },
          { name: 'dev', type: 'teams', to: [], url: 'https://hooks.example.org/dev' },
        ],
      })
    );
  });
});
