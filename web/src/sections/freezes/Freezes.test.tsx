import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, fireEvent } from '@testing-library/react';

import Freezes from './Freezes.tsx';
import FreezeNotice from './FreezeNotice.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const freeze = {
  id: 4,
  name: 'Work hours',
  reason: 'People are working.',
  enabled: true,
  starts_at: null,
  ends_at: null,
  cron: '0 6 * * 1,2,3,4,5',
  duration: 960,
  time_zone: 'UTC',
  skip: false,
  exempt_jobs: [12],
  active: true,
  active_until: '2030-01-01T22:00:00Z',
  next_start: '2030-01-02T06:00:00Z',
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.get.mockImplementation(async (url: string) => ({
    data: url.endsWith('/jobs')
      ? [
          { id: 12, name: 'Check disks', owner: 'ann' },
          { id: 13, name: 'Ping', owner: 'bob' },
        ]
      : [freeze],
  }));
  mocks.post.mockResolvedValue({ data: {} });
  mocks.put.mockResolvedValue({ data: {} });
});

const show = (page: React.ReactElement) =>
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>{page}</QueryClientProvider>
    </MemoryRouter>
  );

it('plans a single freeze in its time zone', async () => {
  const user = userEvent.setup();
  show(<Freezes />);
  await user.click(await screen.findByRole('button', { name: 'New freeze' }));
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'Holidays');
  const zone = screen.getByRole('combobox', { name: 'Time zone' });
  await user.clear(zone);
  await user.type(zone, 'Europe/Berlin');
  await user.click(await screen.findByRole('option', { name: 'Europe/Berlin' }));
  fireEvent.change(screen.getByLabelText(/^From/), { target: { value: '2030-01-04T00:00' } });
  fireEvent.change(screen.getByLabelText(/^Until/), { target: { value: '2030-01-03T00:00' } });
  expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  fireEvent.change(screen.getByLabelText(/^Until/), { target: { value: '2030-01-07T06:00' } });
  await user.click(screen.getByRole('combobox', { name: 'Schedules, webhooks and API tokens' }));
  await user.click(screen.getByRole('option', { name: 'Don’t start' }));
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  expect(mocks.post.mock.calls[0]).toEqual([
    '/api/v1/freezes',
    {
      name: 'Holidays',
      reason: '',
      enabled: true,
      starts_at: '2030-01-03T23:00:00.000Z',
      ends_at: '2030-01-07T05:00:00.000Z',
      cron: '',
      duration: 0,
      time_zone: 'Europe/Berlin',
      skip: true,
      exempt_jobs: [],
    },
  ]);
});

it('changes a freeze that comes back', async () => {
  const user = userEvent.setup();
  show(<Freezes />);
  expect(await screen.findByText('On now')).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Change' }));
  expect(await screen.findByText('Check disks (ann)')).toBeInTheDocument();
  const hours = screen.getByRole('spinbutton', { name: /Hours/ });
  expect(hours).toHaveValue(16);
  await user.clear(hours);
  expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  await user.type(hours, '12.5');
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.put).toHaveBeenCalled());
  expect(mocks.put.mock.calls[0]).toEqual([
    '/api/v1/freezes/4',
    expect.objectContaining({
      cron: '0 6 * * 1,2,3,4,5',
      duration: 750,
      starts_at: null,
      ends_at: null,
      exempt_jobs: [12],
    }),
  ]);
});

it('warns only while a freeze is on', async () => {
  const first = show(<FreezeNotice />);
  expect(await screen.findByText('Work hours')).toBeInTheDocument();
  expect(screen.getByRole('alert')).toHaveTextContent('What you start yourself still runs.');
  first.unmount();
  mocks.get.mockResolvedValue({ data: [{ ...freeze, active: false, active_until: null }] });
  show(<FreezeNotice />);
  await waitFor(() => expect(mocks.get).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});
