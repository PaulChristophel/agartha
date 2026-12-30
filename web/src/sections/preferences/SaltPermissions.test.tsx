import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import SaltPermissions from './SaltPermissions.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { id: 7 } }) }));

const show = (permissions: unknown) => {
  mocks.get.mockResolvedValue({ data: { salt_permissions: JSON.stringify(permissions) } });
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <SaltPermissions />
      </QueryClientProvider>
    </MemoryRouter>
  );
};

beforeEach(() => {
  mocks.get.mockReset();
});

it('shows the permissions of the user', async () => {
  show(['test.ping', { 'web*': ['state.*'] }]);
  expect((await screen.findByText('web*:')).closest('li')).toHaveTextContent('web*: state.*');
  expect(mocks.get).toHaveBeenCalledWith('/api/v1/secure/user_settings/7', expect.anything());
});

it('says when there are none', async () => {
  show([]);
  expect(await screen.findByText('No permissions')).toBeInTheDocument();
});
