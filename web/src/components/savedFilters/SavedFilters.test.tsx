import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import SavedFilters from './SavedFilters.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));

vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: null }) }));

const failed = {
  id: 3,
  page: 'returns',
  name: 'Failed gtad runs',
  query: 'success=false&args=gtad',
  shared: false,
  teams: [{ team_id: 4, team: 'Web team', role: 'use' }],
  owner: 'megadude',
  editable: true,
  manageable: true,
};

const show = (path: string) => {
  const router = createMemoryRouter(
    [{ path: '/returns', element: <SavedFilters page="returns" /> }],
    { initialEntries: [path] }
  );
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
  return router;
};

const openMenu = () => userEvent.click(screen.getByRole('button', { name: /Saved filter/ }));

describe('SavedFilters', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve({ data: url === '/api/v1/saved_filters' ? [failed] : [] })
    );
    [mocks.post, mocks.put, mocks.delete].forEach((mock) => mock.mockResolvedValue({ data: {} }));
  });

  it('replaces the filters and keeps the number of rows', async () => {
    const router = show('/returns?id=web1&page=4&limit=100');
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: /Failed gtad runs/ }));
    expect(router.state.location.search).toBe('?success=false&args=gtad&limit=100');
    expect(
      await screen.findByRole('button', { name: 'Saved filter: Failed gtad runs' })
    ).toBeTruthy();
  });

  it('saves the filters without the times unless asked to', async () => {
    show('/returns?success=false&page=2&limit=50&since=2026-12-01T00:00');
    await openMenu();
    await userEvent.click(screen.getByRole('menuitem', { name: 'Save the current filters…' }));
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'Failures');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/saved_filters', {
      page: 'returns',
      name: 'Failures',
      query: 'success=false',
      shared: false,
      teams: [],
    });
  });

  it('has nothing to save without filters', async () => {
    show('/returns?page=2&order_by=jid+asc');
    await openMenu();
    expect(
      screen
        .getByRole('menuitem', { name: 'Save the current filters…' })
        .getAttribute('aria-disabled')
    ).toBe('true');
  });

  it('renames a filter without changing what it finds', async () => {
    show('/returns?id=web1');
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Edit or delete…' }));
    await userEvent.click(screen.getByRole('button', { name: 'Edit Failed gtad runs' }));
    const name = screen.getByRole('textbox', { name: 'Name' });
    await userEvent.clear(name);
    await userEvent.type(name, 'Broken');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(mocks.put).toHaveBeenCalledWith(
      '/api/v1/saved_filters/3',
      expect.objectContaining({ name: 'Broken', query: failed.query, teams: failed.teams })
    );
  });

  it('asks before deleting', async () => {
    show('/returns');
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Edit or delete…' }));
    await userEvent.click(screen.getByRole('button', { name: 'Delete Failed gtad runs' }));
    expect(screen.getByText('It is shared, so others lose it too.')).toBeTruthy();
    expect(mocks.delete).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(mocks.delete).toHaveBeenCalledWith('/api/v1/saved_filters/3'));
  });
});
