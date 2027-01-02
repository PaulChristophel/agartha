import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import InventoriesView from './InventoriesView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const web = {
  id: 3,
  name: 'Web servers',
  description: '',
  tgt: 'web*',
  tgtType: 'glob',
  shared: false,
  teams: [{ team_id: 4, team: 'Web team', role: 'edit' }],
  owner: 'me',
  editable: true,
  manageable: true,
  edited_by: 'other',
  used_by: 2,
  used_by_trees: 1,
};

const show = async () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <InventoriesView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await screen.findByText('Web servers');
};

describe('InventoriesView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockImplementation(async (url: string) => ({
      data:
        url === '/api/v1/teams'
          ? []
          : [
              web,
              {
                ...web,
                id: 4,
                name: 'Foreign',
                owner: 'other',
                editable: false,
                manageable: false,
              },
            ],
    }));
    mocks.put.mockResolvedValue({});
  });

  it('warns that jobs follow a change', async () => {
    const user = userEvent.setup();
    await show();
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: 'Delete' })).toHaveLength(1);
    expect(screen.getAllByText('Changed by other')[0]).toBeVisible();
    expect(screen.getAllByRole('button', { name: 'Copy' })).toHaveLength(1);
    expect(screen.getAllByRole('link', { name: 'Open in Run' })[0]).toHaveAttribute(
      'href',
      '/run?tgt=3&tgt_type=inventory&fun=test.ping'
    );

    await user.click(screen.getByRole('button', { name: 'Edit' }));
    expect(screen.getByText(/2 saved jobs use this inventory/)).toBeVisible();
    await user.type(screen.getByRole('textbox', { name: 'Target' }), '.example');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith(
        '/api/v1/inventories/3',
        expect.objectContaining({
          tgt: 'web*.example',
          tgtType: 'glob',
          shared: false,
          teams: web.teams,
        })
      )
    );
  });

  it('gives minions Ansible groups', async () => {
    const user = userEvent.setup();
    await show();
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(screen.getByRole('button', { name: 'Add group' }));
    await user.type(screen.getByRole('textbox', { name: /^Name/ }), 'front');
    await user.type(screen.getByRole('textbox', { name: 'Minions' }), 'web1, web2*');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText('front: web1, web2*')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeVisible());
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith(
        '/api/v1/inventories/3',
        expect.objectContaining({
          ansible: {
            variables: {},
            groups: [{ name: 'front', minions: ['web1', 'web2*'], variables: {} }],
          },
        })
      )
    );
  });
});
