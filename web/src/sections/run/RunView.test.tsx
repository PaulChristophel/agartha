import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import RunView from './RunView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: mocks.get, post: mocks.post, isAxiosError: () => false },
  isApiError: () => false,
}));

const renderAt = async (search: string) => {
  window.history.replaceState({}, '', `/run${search}`);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <RunView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await screen.findByLabelText('Function');
};

const sentPayload = () => mocks.post.mock.calls[0][1][0];

describe('RunView', () => {
  beforeEach(() => {
    sessionStorage.clear();
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve({
        data:
          url === '/api/v1/inventories'
            ? [{ id: 3, name: 'Web', tgt: 'web*', tgtType: 'glob' }]
            : { results: [] },
      })
    );
    mocks.post.mockResolvedValue({ data: { return: [{ alpha: true }] } });
  });

  it('keeps async and batch available together and honors the batch size', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=*&fun=test.ping');

    await user.click(screen.getByRole('checkbox', { name: 'Async' }));
    await user.type(screen.getByLabelText('Batch'), '10%');
    expect(screen.getByRole('checkbox', { name: 'Async' })).toBeChecked();
    expect(screen.getByLabelText('Batch')).toHaveValue('10%');

    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(sentPayload()).toMatchObject({ client: 'local_batch', batch: '10%', tgt: '*' });
    await waitFor(() => expect(window.location.search).toContain('async=true&batch=10%25'));
  });

  it('runs on a saved inventory', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=3&tgt_type=inventory&fun=test.ping');
    expect(await screen.findByText('glob: web*')).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(await screen.findByText(/salt 'web\*' test.ping/)).toBeVisible();
    expect(sentPayload()).toMatchObject({ tgt: 'web*', tgt_type: 'glob' });
  });

  it('links an asynchronous submission to its job details', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({
      data: { return: [{ jid: '20260904120000000000', minions: ['alpha'] }] },
    });
    await renderAt('?async=true&tgt=alpha&fun=test.ping');
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(
      await screen.findByRole('link', { name: 'View job 20260904120000000000' })
    ).toHaveAttribute('href', '/job/20260904120000000000');
  });

  it('adds test=True when testing and reports failures', async () => {
    const user = userEvent.setup();
    mocks.post.mockRejectedValue(new Error('Request failed'));
    await renderAt('?tgt=alpha&fun=state.apply');
    await user.click(screen.getByRole('button', { name: 'Test' }));
    expect(sentPayload().kwarg).toEqual({ test: true });
    expect(await screen.findByText('Request failed')).toBeInTheDocument();
  });

  it('fills in the form with a recent command, without running it', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=web*&fun=state.apply&args=gtad&batch=10');
    await user.click(screen.getByRole('button', { name: 'Run' }));
    const field = screen.getByLabelText('Function');
    await user.clear(field);
    await user.type(field, 'user.add');
    await user.type(screen.getByLabelText('Keyword Arguments'), 'password=abc');
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledTimes(2);

    await user.click(screen.getByRole('button', { name: 'Recent commands' }));
    expect(screen.queryByRole('menuitem', { name: /password/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole('menuitem', { name: /state.apply gtad/ }));
    expect(screen.getByLabelText('Function')).toHaveValue('state.apply');
    expect(screen.getByLabelText('Arguments')).toHaveValue('gtad');
    expect(screen.getByLabelText('Keyword Arguments')).toHaveValue('');
    expect(screen.getByLabelText('Batch')).toHaveValue('10');
    expect(mocks.post).toHaveBeenCalledTimes(2);
  });

  it('fills in a tested command too', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=web*&fun=state.apply');
    await user.click(screen.getByRole('button', { name: 'Test' }));
    await user.click(screen.getByRole('button', { name: 'Recent commands' }));
    await user.click(screen.getByRole('menuitem', { name: /test=/ }));
    expect(screen.getByLabelText('Keyword Arguments')).toHaveValue('test=True');
  });

  it('shows documentation for the function', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({
      data: { return: [{ alpha: { 'test.ping': 'Used to make sure the minion is up' } }] },
    });
    await renderAt('?tgt=alpha&fun=test.ping');
    await user.click(screen.getByRole('button', { name: 'Function documentation' }));
    expect(await screen.findByText(/make sure the minion is up/)).toBeInTheDocument();
    expect(sentPayload()).toMatchObject({ fun: 'sys.doc', tgt: 'alpha' });
  });
});
