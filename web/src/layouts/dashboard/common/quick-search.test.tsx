import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import QuickSearch from './quick-search';

const mocks = vi.hoisted(() => ({ get: vi.fn(), superuser: false }));
vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get },
  isApiError: (error: unknown) => Boolean((error as { status?: number }).status),
}));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { is_superuser: mocks.superuser } }),
}));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => ({}), isFullAccess: () => true }));

const show = () => {
  const router = createMemoryRouter([{ path: '*', element: <QuickSearch /> }]);
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
  return router;
};
const address = (router: ReturnType<typeof show>) =>
  router.state.location.pathname + router.state.location.search;

describe('the search in the header', () => {
  beforeEach(() => {
    mocks.superuser = false;
    mocks.get.mockReset().mockResolvedValue({
      data: {
        results: [{ minion_id: 'web1' }, { minion_id: 'my-web2' }],
        paging: { num_pages: 6, count: 41 },
      },
    });
  });

  it('opens a minion by part of its name', async () => {
    const router = show();
    await userEvent.keyboard('/web');
    expect(screen.getByRole('combobox', { name: 'Search' })).toHaveValue('web');
    await userEvent.click(await screen.findByText('my-web2'));
    expect(address(router)).toBe('/minion/my-web2');
    expect(mocks.get).toHaveBeenCalledTimes(1);
    expect(mocks.get.mock.calls[0][1].params).toMatchObject({ minion_id: '*web*' });
    expect(screen.getByRole('combobox', { name: 'Search' })).toHaveValue('');
  });

  it('lists all minions that match', async () => {
    const router = show();
    await userEvent.type(screen.getByRole('combobox'), 'web');
    await userEvent.click(await screen.findByText('All 41 minions with “web”'));
    expect(address(router)).toBe('/minions?minion_id=*web');
  });

  it('opens a pasted job with Enter', async () => {
    const router = show();
    await userEvent.click(screen.getByRole('combobox'));
    await userEvent.paste(' 20261222000000000001 ');
    await screen.findByText('Job 20261222000000000001');
    await userEvent.keyboard('{Enter}');
    await waitFor(() => expect(address(router)).toBe('/job/20261222000000000001'));
  });

  it('finds the pages of the menu that the user can open', async () => {
    mocks.get.mockRejectedValue({ status: 404 });
    show();
    await userEvent.type(screen.getByRole('combobox'), 'audit');
    expect(await screen.findByText('Nothing found.')).toBeInTheDocument();
    mocks.superuser = true;
    await userEvent.type(screen.getByRole('combobox'), ' ');
    expect(await screen.findByText('Audit log')).toBeInTheDocument();
  });
});
