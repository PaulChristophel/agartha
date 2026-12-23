import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import KeysView from './KeysView.tsx';

const mocks = vi.hoisted(() => ({
  acceptKeys: vi.fn(),
  deleteKeys: vi.fn(),
  rejectKeys: vi.fn(),
  useFingerprints: vi.fn(),
  keys: {} as Record<string, unknown>,
}));

vi.mock('src/hooks/netapi/wheel/useFingerprints.ts', () => ({
  default: mocks.useFingerprints,
}));
vi.mock('src/hooks/netapi/wheel/useKeys.ts', () => ({ default: () => mocks.keys }));
vi.mock('src/hooks/netapi/wheel/useAcceptKeyDict.ts', () => ({
  default: () => ({ acceptKeys: mocks.acceptKeys }),
}));
vi.mock('src/hooks/netapi/wheel/useDeleteKeyDict.ts', () => ({
  default: () => ({ deleteKeys: mocks.deleteKeys }),
}));
vi.mock('src/hooks/netapi/wheel/useRejectKeyDict.ts', () => ({
  default: () => ({ rejectKeys: mocks.rejectKeys }),
}));

const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
const page = (path = '/keys') => (
  <QueryClientProvider client={client}>
    <MemoryRouter initialEntries={[path]}>
      <KeysView />
    </MemoryRouter>
  </QueryClientProvider>
);
const show = (path?: string) => render(page(path));

const keys = {
  minions: ['web1', 'web2'],
  minionsDenied: [],
  minionsPre: ['pending-minion'],
  minionsRejected: ['old1'],
  isLoading: false,
  error: null,
};

describe('KeysView', () => {
  beforeEach(() => {
    mocks.keys = keys;
    mocks.acceptKeys.mockReset().mockResolvedValue(undefined);
    mocks.deleteKeys.mockReset().mockResolvedValue(undefined);
    mocks.rejectKeys.mockReset().mockResolvedValue(undefined);
  });

  const select = (name: string) => userEvent.click(screen.getByRole('checkbox', { name }));
  const press = (name: string) => userEvent.click(screen.getByRole('button', { name }));

  it('submits selected pending keys through the accept action', async () => {
    show();

    await select('pending-minion');
    await press('Accept');

    await waitFor(() =>
      expect(mocks.acceptKeys).toHaveBeenCalledWith({
        match: { minions: ['pending-minion'] },
        include_rejected: true,
        include_denied: true,
      })
    );
  });

  it('asks before accepting a rejected key', async () => {
    show();
    await select('old1');
    await press('Accept');
    expect(mocks.acceptKeys).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog', { name: 'Accept 1 key?' })).toBeInTheDocument();
  });

  it('deletes only after confirming, grouped by state', async () => {
    show();
    await select('select all minions');
    await press('Delete');
    expect(screen.getByRole('dialog', { name: 'Delete 4 keys?' })).toBeInTheDocument();
    expect(mocks.deleteKeys).not.toHaveBeenCalled();

    await press('Delete');
    expect(mocks.deleteKeys).toHaveBeenCalledWith({
      match: {
        minions: ['web1', 'web2'],
        minions_pre: ['pending-minion'],
        minions_rejected: ['old1'],
      },
    });
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('keeps the selection and says why when rejecting fails', async () => {
    mocks.rejectKeys.mockRejectedValue(new Error('No permission'));
    show();
    await select('web1');
    await press('Reject');
    await press('Reject');
    expect(await screen.findByText(/Couldn’t reject 1 key: No permission/)).toBeInTheDocument();
    expect(screen.getByText('1 selected')).toBeInTheDocument();
  });

  it('keeps the same minion selected when the list changes', async () => {
    const { rerender } = show();
    await select('web2');
    mocks.keys = { ...keys, minions: ['new', 'web1', 'web2'] };
    rerender(page());
    await press('Delete');
    await press('Delete');
    expect(mocks.deleteKeys).toHaveBeenCalledWith({ match: { minions: ['web2'] } });
  });

  it('goes back to the first page when filtering', async () => {
    mocks.keys = { ...keys, minions: Array.from({ length: 60 }, (_, index) => `node${index}`) };
    show();
    await userEvent.click(screen.getByRole('button', { name: /next page/i }));
    await userEvent.type(screen.getByLabelText('Filter by Minion ID'), 'node');
    expect(screen.getByText(/^1–/)).toBeInTheDocument();
  });

  it('shows the keys in one state, which selecting all keeps to', async () => {
    show('/keys?state=pending');
    expect(screen.getByText('pending-minion')).toBeInTheDocument();
    expect(screen.queryByText('web1')).not.toBeInTheDocument();
    await select('select all minions');
    await press('Delete');
    await press('Delete');
    expect(mocks.deleteKeys).toHaveBeenCalledWith({ match: { minions_pre: ['pending-minion'] } });
  });

  it('shows all states again', async () => {
    show('/keys?state=pending');
    await userEvent.click(screen.getByLabelText('State'));
    await userEvent.click(screen.getByRole('option', { name: 'All' }));
    expect(screen.getByText('web1')).toBeInTheDocument();
  });

  it('shows the fingerprints of the selected keys and keeps them selected', async () => {
    mocks.useFingerprints.mockReturnValue({
      data: {
        minions_pre: { 'pending-minion': '0c:67:e3' },
        minions_denied: { old1: ['aa:bb'] },
      },
    });
    show();
    await select('pending-minion');
    await select('old1');
    await press('Show fingerprints');
    expect(
      await screen.findByRole('row', { name: 'pending-minion pending 0c:67:e3' })
    ).toBeInTheDocument();
    // The fingerprint of another key of the same minion doesn't count.
    expect(screen.getByRole('row', { name: 'old1 rejected Not found' })).toBeInTheDocument();
    expect(mocks.useFingerprints).toHaveBeenCalledWith(['pending-minion', 'old1']);
    await press('Close');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByText('2 selected')).toBeInTheDocument();
  });

  it('says why the fingerprints did not load', async () => {
    mocks.useFingerprints.mockReturnValue({ error: new Error('No permission') });
    show();
    await select('web1');
    await press('Show fingerprints');
    expect(await screen.findByText(/fingerprints: No permission/)).toBeInTheDocument();
  });

  it('links accepted minions to their page', () => {
    show();
    expect(screen.getByRole('link', { name: 'web1' })).toHaveAttribute('href', '/minion/web1');
    expect(screen.queryByRole('link', { name: 'pending-minion' })).not.toBeInTheDocument();
  });

  it('shows a loading failure and an empty filter result', async () => {
    mocks.keys = { ...keys, error: new Error('Salt is down') };
    show();
    expect(screen.getByText(/Couldn’t load the keys: Salt is down/)).toBeInTheDocument();
    mocks.keys = keys;
    await userEvent.type(screen.getByLabelText('Filter by Minion ID'), 'zzz');
    expect(screen.getByText('No keys match.')).toBeInTheDocument();
  });
});
