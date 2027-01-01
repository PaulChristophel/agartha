import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within, waitFor } from '@testing-library/react';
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
    mocks.post.mockReset();
    sessionStorage.clear();
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve({
        data:
          url === '/api/v1/inventories'
            ? [{ id: 3, name: 'Web', tgt: 'web*', tgtType: 'glob' }]
            : url === '/api/v1/freezes'
              ? []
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

  it('tests a state until the box is unchecked, and then asks', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=alpha&fun=state.apply');
    await user.click(screen.getByRole('button', { name: 'Test' }));
    expect(sentPayload().kwarg).toEqual({ test: true });

    await user.click(screen.getByRole('checkbox', { name: /Test only/ }));
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledTimes(1);
    const dialog = within(await screen.findByRole('dialog'));
    expect(dialog.getByText('This changes 1 minion, matching glob “alpha”.')).toBeVisible();
    await user.click(dialog.getByRole('button', { name: 'Run' }));
    expect(mocks.post).toHaveBeenCalledTimes(2);
    expect(mocks.post.mock.calls[1][1][0].kwarg).toBeUndefined();
    await waitFor(() => expect(window.location.search).toContain('test=false'));
  });

  it.each([
    ['False', 'Run'],
    ['True', 'Test'],
  ])('follows test=%s in the keyword arguments', async (value, button) => {
    const user = userEvent.setup();
    await renderAt(`?tgt=alpha&fun=state.apply&kwargs=test%3D${value}`);
    expect(screen.getByRole('checkbox', { name: /Test only/ })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: button }));
    if (button === 'Run') {
      await user.click(
        within(await screen.findByRole('dialog')).getByRole('button', { name: 'Run' })
      );
    }
    expect(sentPayload().kwarg).toEqual({ test: value === 'True' });
  });

  it('offers no test for functions that would ignore it, and reports failures', async () => {
    const user = userEvent.setup();
    mocks.post.mockRejectedValue(new Error('Request failed'));
    await renderAt('?tgt=alpha&fun=cmd.run&args=uptime');
    expect(screen.queryByRole('checkbox', { name: /Test only/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Test' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Run' }));
    expect(sentPayload().kwarg).toBeUndefined();
    expect(await screen.findByText('Request failed')).toBeInTheDocument();
  });

  it('fills in the form with a recent command, without running it', async () => {
    const user = userEvent.setup();
    await renderAt('?tgt=web*&fun=state.apply&args=gtad&batch=10');
    await user.click(screen.getByRole('button', { name: 'Test' }));
    const field = screen.getByLabelText('Function');
    await user.clear(field);
    await user.type(field, 'user.add');
    await user.type(screen.getByLabelText('Keyword Arguments'), 'password=abc');
    await user.click(screen.getByRole('button', { name: 'Run' }));
    await user.click(
      within(await screen.findByRole('dialog')).getByRole('button', { name: 'Run' })
    );
    expect(mocks.post).toHaveBeenCalledTimes(2);

    await user.click(await screen.findByRole('button', { name: 'Recent commands' }));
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
    expect(screen.getByLabelText('Keyword Arguments')).toHaveValue('');
    expect(screen.getByRole('checkbox', { name: /Test only/ })).toBeChecked();
  });

  it.each([
    ['all minions', '*', { matched: 3, total: 3 }, 'all 3 minions'],
    ['many', 'web*', { matched: 51, total: 340 }, 'about 51 of 340 minions'],
    ['an unknown number', 'x*', { matched: null, total: 340 }, 'an unknown number of the 340'],
  ])('asks before running on %s', async (_name, tgt, count, text) => {
    const user = userEvent.setup();
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve({ data: url.endsWith('/targets/count') ? count : [] })
    );
    await renderAt(`?tgt=${tgt}&fun=cmd.run&args=reboot`);
    await user.click(screen.getByRole('button', { name: 'Run' }));
    const dialog = within(await screen.findByRole('dialog'));
    expect(dialog.getByText(new RegExp(`This runs on ${text}`))).toBeVisible();
    expect(mocks.post).not.toHaveBeenCalled();
    await user.click(dialog.getByRole('button', { name: 'Run' }));
    expect(sentPayload()).toMatchObject({ fun: 'cmd.run', tgt });
  });

  it('runs on a few minions right away', async () => {
    const user = userEvent.setup();
    mocks.get.mockImplementation((url: string) =>
      Promise.resolve({ data: url.endsWith('/targets/count') ? { matched: 4, total: 340 } : [] })
    );
    await renderAt('?tgt=web*&fun=cmd.run&args=uptime');
    await user.click(screen.getByRole('button', { name: 'Run' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(1));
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
