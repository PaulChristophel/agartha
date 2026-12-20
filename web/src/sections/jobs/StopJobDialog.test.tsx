import { it, vi, expect, afterEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, cleanup } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import StopJobDialog from './StopJobDialog.tsx';

const mocks = vi.hoisted(() => ({ ask: vi.fn() }));
vi.mock('../playbooks/salt.ts', async (original) => ({ ...(await original<object>()), ...mocks }));
vi.mock('src/api/client.ts', () => ({ apiClient: {}, isApiError: () => false }));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <StopJobDialog jid="2026" minions={['a', 'b', 'c']} onClose={vi.fn()} />
    </QueryClientProvider>
  );

it('stops a job only where it still runs, and forces it if it stays', async () => {
  const user = userEvent.setup({ delay: null });
  mocks.ask.mockResolvedValue({ a: { pid: 1 }, b: {}, c: false });
  show();
  expect(await screen.findByText(/It still runs on a\./)).toBeInTheDocument();
  expect(screen.getByText(/No answer from c\./)).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Stop' }));
  const force = await screen.findByRole('button', { name: 'Force it to stop' }, { timeout: 4000 });
  mocks.ask.mockResolvedValue({ a: {}, b: {}, c: false });
  await user.click(force);
  expect(await screen.findByText('Stopped on a.', {}, { timeout: 4000 })).toBeInTheDocument();
  const sent = mocks.ask.mock.calls.map(([{ fun, tgt }]) => `${fun} ${tgt}`);
  expect(sent).toEqual([
    'saltutil.find_job a,b,c',
    'saltutil.term_job a',
    'saltutil.find_job a,b,c',
    'saltutil.kill_job a',
    'saltutil.find_job a,b,c',
  ]);
}, 10_000);

it('offers nothing to stop when the job has ended', async () => {
  mocks.ask.mockResolvedValue({ a: {}, b: {}, c: {} });
  show();
  expect(await screen.findByText(/doesn’t run any more/)).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Stop' })).not.toBeInTheDocument();
});
