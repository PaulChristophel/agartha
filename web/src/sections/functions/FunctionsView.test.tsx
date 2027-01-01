import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import FunctionsView from './FunctionsView.tsx';
import { chooses, fillDays, firstDay, failedShare, returnsPath } from './history.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('./DayBars.tsx', () => ({ default: ({ title }: { title: string }) => <p>{title}</p> }));

const count = (fun: string, succeeded: number, failed: number, before: number) => ({
  fun,
  succeeded,
  failed,
  succeeded_before: 10,
  failed_before: before,
});

const answer = (since: string | null) => ({
  data: {
    since,
    days: since ? [{ day: firstDay(1), succeeded: 95, failed: 5 }] : [],
    functions: since ? [count('test.ping', 90, 0, 0), count('runner.state.orch', 5, 5, 1)] : [],
  },
});

const show = (path = '/functions') =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <FunctionsView />
      </MemoryRouter>
    </QueryClientProvider>
  );

const lastQuery = () => (mocks.get.mock.lastCall?.[1].params as URLSearchParams).toString();

describe('FunctionsView', () => {
  beforeEach(() => mocks.get.mockResolvedValue(answer('2020-01-01')));

  it('lists the functions with failures first and compares them', async () => {
    show();
    expect(await screen.findByText('Failed: 5 of 100 (5%), 1 in the 30 days before')).toBeVisible();
    const rows = screen.getAllByRole('row');
    expect(rows[1]).toHaveTextContent('runner.state.orch511050%Returns');
    expect(rows[2]).toHaveTextContent('test.ping00900%Returns');
  });

  it('shows only the functions of a click', async () => {
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'runner.state.orch' }));
    await waitFor(() => expect(lastQuery()).toBe('days=30&fun=runner.state.orch'));
    expect(screen.getAllByRole('row')).toHaveLength(2);
  });

  it('takes the filter from the address', async () => {
    show('/functions?days=90&fun=runner.*');
    expect(await screen.findByText('All runners')).toBeVisible();
    expect(lastQuery()).toBe('days=90&fun=runner.*');
    await waitFor(() => expect(screen.getAllByRole('row')).toHaveLength(2));
  });

  it('compares nothing if the counts are too new', async () => {
    mocks.get.mockResolvedValue(answer(firstDay(40)));
    show();
    expect(await screen.findByText('Failed: 5 of 100 (5%)')).toBeVisible();
    expect(screen.queryByText('30 days before')).toBeNull();
  });

  it('says why there is nothing', async () => {
    mocks.get.mockResolvedValue(answer(null));
    show();
    expect(await screen.findByText(/There are no counts/)).toBeVisible();
  });
});

describe('history', () => {
  it('fills the days without returns, but not those before the first count', () => {
    const today = new Date(2026, 2, 2);
    expect(
      fillDays([{ day: '2026-03-01', succeeded: 1, failed: 2 }], 30, '2026-02-28', today)
    ).toEqual([
      { day: '2026-02-28', succeeded: 0, failed: 0 },
      { day: '2026-03-01', succeeded: 1, failed: 2 },
      { day: '2026-03-02', succeeded: 0, failed: 0 },
    ]);
  });

  it('matches names and their beginnings', () => {
    expect(chooses(['runner.*'], 'runner.state.orch')).toBe(true);
    expect(chooses(['state.apply'], 'state.apply_x')).toBe(false);
    expect(chooses([], 'anything')).toBe(true);
  });

  it('links to the returns of a day', () => {
    const link = (...given: Parameters<typeof returnsPath>) =>
      Object.fromEntries(new URLSearchParams(returnsPath(...given).split('?')[1]));
    expect(link(['runner.*', '{a.b,c.d}'], '2026-12-31', '2026-12-31', true)).toEqual({
      fun: 'runner.*,{a.b,c.d}',
      since: '2026-12-31T00:00',
      until: '2027-01-01T00:00',
      success: 'false',
    });
    expect(link([], '2026-12-01')).toEqual({ since: '2026-12-01T00:00' });
  });

  it('never rounds failures away', () => {
    expect(failedShare(100000, 1)).toBe('<0.1%');
    expect(failedShare(0, 0)).toBe('–');
  });
});
