import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import CredentialsView from './CredentialsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const credential = {
  id: 1,
  name: 'Vault',
  description: '',
  kind: 'variables',
  variables: ['db_password'],
  username: '',
  owner: 'me',
  shared: false,
  teams: [],
  editable: true,
  updated_at: '2026-01-01T03:00:00Z',
};
const show = (credentials: object[]) => {
  mocks.get.mockImplementation(async (url: string) => ({
    data: url.endsWith('/status') ? { enabled: true, stores: [] } : credentials,
  }));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <CredentialsView />
    </QueryClientProvider>
  );
};

describe('CredentialsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('says when there are none', async () => {
    show([]);
    expect(await screen.findByText('No credentials yet.')).toBeInTheDocument();
  });

  it('finds credentials by what they set', async () => {
    const user = userEvent.setup();
    show([credential, { ...credential, id: 2, name: 'Git', variables: [] }]);
    await screen.findByText('Vault');
    await user.type(screen.getByLabelText('Search'), 'db_');
    expect(screen.getByText('Vault')).toBeInTheDocument();
    expect(screen.queryByText('Git')).not.toBeInTheDocument();
  });
});
