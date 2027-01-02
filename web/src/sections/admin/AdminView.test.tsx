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
  two_factor: username === 'bob',
  two_factor_exempt: username === 'bot',
  tokens_only: false,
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
  setting('cleanup.jobs_days', { value: '0', editable: true }),
  setting('auth.require_two_factor', { value: 'off', editable: true }),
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
      data: url.endsWith('/users')
        ? [
            user(1, 'root', true),
            user(2, 'ann', false),
            user(3, 'bob', false),
            user(4, 'bot', false),
          ]
        : settings,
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

  it('marks service accounts and resets a second factor after asking', async () => {
    const actor = userEvent.setup();
    mocks.delete.mockResolvedValue({});
    show();
    expect(await screen.findByRole('switch', { name: 'root is a service account' })).toBeDisabled();
    await actor.click(screen.getByRole('switch', { name: 'ann is a service account' }));
    await actor.click(screen.getByRole('button', { name: 'Change' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/users/2', { two_factor_exempt: true })
    );
    const reset = { name: 'Reset the second factor of bob' };
    await waitFor(() => expect(screen.getByRole('button', reset)).toBeEnabled());
    await actor.click(screen.getByRole('button', reset));
    expect(mocks.delete).not.toHaveBeenCalled();
    await actor.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() =>
      expect(mocks.delete).toHaveBeenCalledWith('/api/v1/admin/users/3/two_factor')
    );
  });

  it('limits only service accounts to API tokens', async () => {
    const actor = userEvent.setup();
    show();
    expect(
      await screen.findByRole('switch', { name: 'ann can only use API tokens' })
    ).toBeDisabled();
    await actor.click(screen.getByRole('switch', { name: 'bot can only use API tokens' }));
    expect(screen.getByText(/won’t be able to sign in any more/)).toBeVisible();
    await actor.click(screen.getByRole('button', { name: 'Change' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/users/4', { tokens_only: true })
    );
  });

  it('warns about services before everyone needs a second factor', async () => {
    const actor = userEvent.setup();
    mocks.put.mockResolvedValue({ data: settings });
    show();
    await actor.click(screen.getByRole('tab', { name: 'Settings' }));
    await actor.click(
      await screen.findByRole('button', { name: 'Change auth.require_two_factor' })
    );
    await actor.click(screen.getByRole('combobox', { name: 'Who' }));
    await actor.click(screen.getByRole('option', { name: /Everyone except/ }));
    expect(screen.getByText(/Scripts and services/)).toBeVisible();
    await actor.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/settings/auth.require_two_factor', {
        value: 'all',
      })
    );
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

  it('warns before it lets old jobs be deleted', async () => {
    const actor = userEvent.setup();
    show();
    await actor.click(await screen.findByRole('tab', { name: 'Settings' }));
    await actor.click(await screen.findByRole('button', { name: 'Change cleanup.jobs_days' }));
    expect(screen.queryByText(/can’t be restored/)).toBeNull();
    const value = screen.getByLabelText('Value');
    await actor.clear(value);
    await actor.type(value, '90');
    expect(screen.getByText(/can’t be restored/)).toBeInTheDocument();
    mocks.put.mockResolvedValue({ data: settings });
    await actor.click(screen.getByRole('button', { name: 'Save' }));
    expect(mocks.put).toHaveBeenCalledWith('/api/v1/admin/settings/cleanup.jobs_days', {
      value: 90,
    });
  });

  it('shows how much Salt stored', async () => {
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/storage')
        ? [{ name: 'salt_returns', bytes: 3 * 1024 ** 3, rows: null, oldest: null, keep_days: 90 }]
        : url.endsWith('/status')
          ? {
              migration: 6,
              dirty: false,
              salt: '',
              salt_url: '',
              users: 1,
              active: 1,
              superusers: 1,
            }
          : [],
    }));
    show();
    await userEvent.click(screen.getByRole('tab', { name: 'Status' }));
    expect(await screen.findByRole('row', { name: /salt_returns/ })).toHaveTextContent(
      'salt_returns3 GBUnknownNoneAfter 90 days'
    );
  });

  it.each([true, false])(
    'tells on every tab whether the database is too old: %s',
    async (outdated) => {
      mocks.get.mockImplementation(async (url: string) => ({
        data: url.endsWith('/status') ? { outdated, missing: ['change_freezes'] } : [],
      }));
      show();
      await waitFor(() =>
        expect(mocks.get).toHaveBeenCalledWith(expect.stringMatching(/status$/), expect.anything())
      );
      if (outdated) {
        const warning = await screen.findByText(/too old for this version/);
        expect(warning).toHaveTextContent('Run “agartha migrate”');
        expect(warning).toHaveTextContent('Missing: change_freezes.');
      } else {
        expect(await screen.findByRole('table', { name: 'Users' })).toBeInTheDocument();
        expect(screen.queryByText(/too old for this version/)).not.toBeInTheDocument();
      }
    }
  );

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
