import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import AdminView from './AdminView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }));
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
        ? [user(1, 'root', true), user(2, 'ann', false)]
        : [
            {
              key: 'db.password',
              env: 'AGARTHA_DB_PASSWORD',
              value: '',
              source: 'environment',
              secret: true,
              set: true,
            },
          ],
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
});
