import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import TransferButtons from './TransferButtons.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), downloadBlob: vi.fn() }));

vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/utils/downloadBlob.ts', () => ({ downloadBlob: mocks.downloadBlob }));

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <TransferButtons />
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('TransferButtons', () => {
  beforeEach(() => vi.clearAllMocks());

  it('exports what the user owns unless something else is chosen', async () => {
    mocks.get.mockImplementation((url: string) => {
      if (url.endsWith('export')) return Promise.resolve({ data: 'agartha: 1\n' });
      if (url.endsWith('saved_jobs')) {
        return Promise.resolve({
          data: [
            { id: 3, name: 'Mine', owner: 'me' },
            { id: 4, name: 'Theirs', owner: 'ann' },
          ],
        });
      }
      return Promise.resolve({
        data: url.endsWith('playbooks') ? [{ id: 7, name: 'Site', owner: 'me' }] : [],
      });
    });
    show();
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    expect(await screen.findByRole('checkbox', { name: 'Mine' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Theirs (ann)' })).not.toBeChecked();
    await userEvent.click(screen.getByRole('checkbox', { name: 'Theirs (ann)' }));
    await userEvent.click(screen.getByRole('checkbox', { name: 'Site' }));
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    await waitFor(() => expect(mocks.downloadBlob).toHaveBeenCalledOnce());
    expect(mocks.get.mock.calls.at(-1)?.[1]).toMatchObject({ params: { jobs: '3,4' } });
  });

  it('shows what an import would do before it stores anything', async () => {
    const items = [{ kind: 'saved_job', name: 'Ping', action: 'create' }];
    mocks.post
      .mockResolvedValueOnce({ data: { items: [], problems: ['No credential X.'], stored: false } })
      .mockResolvedValueOnce({ data: { items, problems: [], stored: false } })
      .mockResolvedValueOnce({ data: { items, problems: [], stored: true } });
    show();
    await userEvent.click(screen.getByRole('button', { name: 'Import file' }));
    await userEvent.upload(screen.getByLabelText('File'), new File(['agartha: 1'], 'a.yaml'));
    expect(await screen.findByText('No credential X.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
    await userEvent.click(screen.getByRole('checkbox', { name: /same names/ }));
    expect(await screen.findByText('Will be added')).toBeInTheDocument();
    expect(mocks.post.mock.calls[1][1]).toEqual({
      content: 'agartha: 1',
      update: true,
      check: true,
      runner: '',
    });
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByText('Added')).toBeInTheDocument();
    expect(mocks.post.mock.calls[2][1]).toMatchObject({ check: false });
  });

  it('asks for a runner and shows what an export of Tower leaves out', async () => {
    const data = {
      items: [{ kind: 'inventory', name: 'Lobby', action: 'create' }],
      problems: [],
      tower: true,
      left: [{ text: 'There is no credential called Pi.', names: ['Saved job A', 'Saved job B'] }],
      notes: [{ text: 'Left out hosts that are turned off.', names: ['Inventory Lobby'] }],
    };
    mocks.post
      .mockResolvedValueOnce({ data: { ...data, stored: false } })
      .mockResolvedValueOnce({ data: { ...data, stored: true } });
    show();
    await userEvent.click(screen.getByRole('button', { name: 'Import file' }));
    await userEvent.upload(screen.getByLabelText('File'), new File(['{}'], 'tower.json'));
    expect(await screen.findByText('Will be left out')).toBeVisible();
    expect(screen.getByText('Saved job A, Saved job B')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
    await userEvent.type(screen.getByRole('textbox', { name: /Runner/ }), 'runner1');
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByText('Left out')).toBeVisible();
    expect(mocks.post.mock.lastCall?.[1]).toMatchObject({ check: false, runner: 'runner1' });
  });
});
