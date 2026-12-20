import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import AuditLogView from './AuditLogView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), superuser: true }));

vi.mock('src/api/client.ts', () => ({ apiClient: { get: mocks.get }, isApiError: () => false }));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { is_superuser: mocks.superuser } }),
}));

const entry = {
  time: '2026-12-19T12:00:00Z',
  client_ip: '192.0.2.1',
  user_agent: 'browser',
  known: true,
  username: 'alice',
};
const entries = [
  {
    ...entry,
    id: 2,
    action: 'salt.run',
    summary: 'cmd.run on web*',
    status: 200,
    details: {
      jids: ['2026'],
      commands: [
        { client: 'local_async', function: 'cmd.run', target: 'web*', arguments: '["id"]' },
      ],
    },
  },
  {
    ...entry,
    id: 1,
    known: false,
    username: 'mallory',
    action: 'auth.login',
    summary: 'Sign in',
    status: 401,
    details: { reason: 'invalid local credentials', method: 'local' },
  },
];

const renderLog = (path = '/audit-log') =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <AuditLogView />
      </MemoryRouter>
    </QueryClientProvider>
  );

const lastParams = () => mocks.get.mock.lastCall?.[1].params;

describe('AuditLogView', () => {
  beforeEach(() => {
    mocks.superuser = true;
    mocks.get.mockReset().mockResolvedValue({ data: { count: 120, results: entries } });
  });

  it('shows sign-ins and commands with their details', async () => {
    renderLog();
    expect(await screen.findByText('mallory (not verified)')).toBeVisible();
    expect(screen.getByText('invalid local credentials')).toBeVisible();
    expect(screen.getByText('Failed')).toBeVisible();
    await userEvent.click(screen.getAllByRole('button', { name: 'Details' })[0]);
    expect(screen.getByRole('link', { name: '2026' })).toHaveAttribute('href', '/job/2026');
    expect(screen.getByText(/local_async cmd.run on web\*/)).toHaveTextContent('["id"]');
  });

  it('starts over at the first page when a filter changes', async () => {
    renderLog('/audit-log?page=2&category=auth');
    await screen.findByText('mallory (not verified)');
    expect(lastParams()).toMatchObject({ page: 2, category: 'auth' });
    await userEvent.click(screen.getByRole('checkbox', { name: 'Only failed' }));
    await waitFor(() => expect(lastParams()).toMatchObject({ page: 1, failed: true }));
    await userEvent.type(screen.getByLabelText(/User, action/), 'bob');
    await waitFor(() => expect(lastParams()).toMatchObject({ search: 'bob', category: 'auth' }));
  });

  it('asks for nothing unless the user is a superuser', () => {
    mocks.superuser = false;
    renderLog();
    expect(screen.getByText('Only superusers can see the audit log.')).toBeVisible();
    expect(mocks.get).not.toHaveBeenCalled();
  });
});
