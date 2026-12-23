import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';

import MinionsTable from './MinionsTable.tsx';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  delete: vi.fn(),
  deleteKeys: vi.fn(),
}));

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get, post: mocks.post, delete: mocks.delete, isAxiosError: () => false },
  isApiError: () => false,
}));
vi.mock('src/hooks/netapi/wheel/useDeleteKeyDict.ts', () => ({
  default: () => ({ deleteKeys: mocks.deleteKeys }),
}));

const queryParams = { page: 1, limit: 50 };
const setPage = vi.fn();

describe('MinionsTable', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockResolvedValue({
      data: {
        results: ['web1', 'web2'].map((name) => ({
          id: `id-${name}`,
          minion_id: name,
          alter_time: '2026-12-19T17:20:41Z',
        })),
        paging: { num_pages: 1, count: 2 },
      },
    });
    mocks.post.mockResolvedValue({ data: {} });
    mocks.delete.mockResolvedValue({ data: {} });
    mocks.deleteKeys.mockResolvedValue(undefined);
  });

  const renderAndSelect = async () => {
    render(
      <MemoryRouter>
        <MinionsTable
          queryParams={queryParams}
          setLimit={vi.fn()}
          setPage={setPage}
          setOrderBy={vi.fn()}
        />
      </MemoryRouter>
    );
    await screen.findByText('web1');
    expect(screen.getByRole('button', { name: 'run' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'refresh' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'delete' })).toBeDisabled();
    await userEvent.click(screen.getAllByRole('checkbox')[1]);
  };

  const confirmDelete = async () => {
    await userEvent.click(screen.getByRole('button', { name: 'delete' }));
    expect(mocks.deleteKeys).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }));
  };

  it('deletes after confirming, then reloads the first page', async () => {
    await renderAndSelect();
    await confirmDelete();
    await waitFor(() => expect(mocks.get).toHaveBeenCalledTimes(2));
    expect(mocks.deleteKeys).toHaveBeenCalledWith({ match: { minions: ['web1'] } });
    expect(mocks.delete).toHaveBeenCalledWith('/api/v1/salt_cache/uuid/id-web1');
    expect(setPage).toHaveBeenCalledWith(1);
    expect(mocks.get.mock.calls[1][0]).toContain('page=1&');
  });

  it('keeps the cached data when the key was not deleted', async () => {
    mocks.deleteKeys.mockRejectedValue(new Error('No permission'));
    await renderAndSelect();
    await confirmDelete();
    expect(await screen.findByText(/nothing was deleted: No permission/)).toBeInTheDocument();
    expect(mocks.delete).not.toHaveBeenCalled();
  });

  it('names minions whose cached data could not be deleted', async () => {
    mocks.delete.mockRejectedValue(new Error('Database error'));
    await renderAndSelect();
    await confirmDelete();
    expect(
      await screen.findByText(/not the cached data of web1 \(Database error\)/)
    ).toBeInTheDocument();
  });

  it('shows why a refresh failed', async () => {
    mocks.post.mockRejectedValue(new Error('Salt is down'));
    await renderAndSelect();
    await userEvent.click(screen.getByRole('button', { name: 'refresh' }));
    expect(await screen.findByText(/Couldn’t refresh 1 minion: Salt is down/)).toBeInTheDocument();
  });
});
