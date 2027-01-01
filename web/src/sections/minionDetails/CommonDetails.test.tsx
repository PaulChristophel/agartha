import { AxiosError } from 'axios';
import { MemoryRouter } from 'react-router-dom';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { ApiError } from 'src/api/client.ts';

import CommonDetails from './CommonDetails.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', async (load) => ({
  ...(await load<object>()),
  apiClient: { get: mocks.get },
}));

const apiError = (message: string, status: number) =>
  new ApiError(new AxiosError(message, undefined, undefined, undefined, { status } as never));
const NOT_FOUND = apiError('Nothing here', 404);
let lastReturn: () => Promise<unknown>;
let highstate: () => Promise<unknown>;

const show = () =>
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <MemoryRouter>
        <CommonDetails minion="web1" grainData={{ id: 'web1' }} />
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('CommonDetails', () => {
  beforeEach(() => {
    lastReturn = () => Promise.reject(NOT_FOUND);
    highstate = () => Promise.reject(NOT_FOUND);
    mocks.get
      .mockReset()
      .mockImplementation((url: string) =>
        url === '/api/v1/salt_return' ? lastReturn() : highstate()
      );
  });

  it('links to the last job of exactly this minion, however old', async () => {
    lastReturn = () =>
      Promise.resolve({
        data: {
          results: [{ id: 'web1', jid: '2026', alter_time: '2026-01-05T10:00:00Z' }],
          paging: { num_pages: 1, count: 1 },
        },
      });
    highstate = () =>
      Promise.resolve({
        data: {
          alter_time: '2026-01-04T10:00:00Z',
          return: { 'cmd_|-a_|-a_|-run': { result: false } },
        },
      });
    show();
    expect(await screen.findByRole('link', { name: /05 Jan 2026/ })).toHaveAttribute(
      'href',
      '/return/2026/web1/'
    );
    expect(screen.getByRole('link', { name: /04 Jan 2026/ })).toHaveAttribute(
      'href',
      '/conformity/web1/'
    );
    expect(screen.getByText('Non-conforming')).toBeInTheDocument();
    const { params } = mocks.get.mock.calls.find(([url]) => url === '/api/v1/salt_return')![1];
    expect(params).toMatchObject({ id: 'web1', since: '1970-01-01T00:00:00.000Z' });
  });

  it('tells a minion without jobs and highstates from a failing one', async () => {
    show();
    expect(await screen.findByText('No highstate')).toBeInTheDocument();
    expect(await screen.findAllByText('None on record')).toHaveLength(2);
  });

  it('shows errors and keeps the other details', async () => {
    lastReturn = () => Promise.reject(apiError('Database error', 500));
    highstate = lastReturn;
    show();
    expect(await screen.findAllByText('Couldn’t load: Database error')).toHaveLength(2);
    expect(screen.getByText('Unknown')).toBeInTheDocument();
    expect(screen.getByText('FQDN')).toBeInTheDocument();
  });

  it.each([
    ['Conforming', { 'cmd_|-a_|-a_|-run': { result: true } }],
    ['Non-conforming', { 'cmd_|-a_|-a_|-run': { result: false } }],
    ['Failed to run', ['Rendering SLS "base:web" failed']],
  ])('shows a highstate as %s, like the conformity page', async (label, returned) => {
    highstate = () =>
      Promise.resolve({ data: { alter_time: '2026-01-04T10:00:00Z', return: returned } });
    show();
    expect(await screen.findByText(label)).toBeInTheDocument();
  });
});
