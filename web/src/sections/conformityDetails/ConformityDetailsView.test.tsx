import React from 'react';
import { it, vi, expect, describe } from 'vitest';
import userEvent from '@testing-library/user-event';
import { act, render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  Link,
  Route,
  Routes,
  MemoryRouter,
  RouterProvider,
  createMemoryRouter,
} from 'react-router-dom';

import { apiClient } from 'src/api/client.ts';

import ConformityDetailsView from './ConformityDetailsView.tsx';

vi.mock('src/api/client.ts', () => ({
  apiClient: { get: vi.fn().mockRejectedValue(new Error('No high_states present.')) },
  isApiError: () => false,
}));

describe('ConformityDetailsView', () => {
  it('explains a missing highstate and doesn’t render again and again', async () => {
    const renders = vi.fn();
    render(
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <MemoryRouter initialEntries={['/conformity/web1']}>
          <Link to="/other">Leave</Link>
          <Routes>
            <Route
              path="/conformity/:id"
              element={
                <React.Profiler id="view" onRender={renders}>
                  <ConformityDetailsView />
                </React.Profiler>
              }
            />
            <Route path="/other" element="Another page" />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );
    expect(await screen.findByText('No high_states present.')).toBeVisible();
    await new Promise((resolve) => {
      setTimeout(resolve, 200);
    });
    expect(renders.mock.calls.length).toBeLessThan(15);
    await userEvent.click(screen.getByText('Leave'));
    expect(await screen.findByText('Another page')).toBeVisible();
  });

  it.each([
    ['changed', 'changed-ok'],
    ['unchanged', 'unchanged-ok'],
  ])('leaves failed states out of the %s filter, like the counts', async (filter, shown) => {
    const states = {
      'cmd_|-changed-ok_|-a_|-run': { result: true, changes: { pid: 1 } },
      'cmd_|-changed-failed_|-b_|-run': { result: false, changes: { pid: 2 } },
      'cmd_|-unchanged-ok_|-c_|-run': { result: true, changes: {} },
      'cmd_|-unchanged-failed_|-d_|-run': { result: false, changes: {} },
    };
    vi.mocked(apiClient.get).mockResolvedValue({
      data: { id: 'web1', jid: '1', fun: 'state.apply', return: states, success: false },
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={[`/conformity/web1?filter=${filter}`]}>
          <Routes>
            <Route path="/conformity/:id" element={<ConformityDetailsView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );
    expect(await screen.findByText(shown, { selector: 'p' })).toBeVisible();
    expect(screen.queryByText(/-failed$/)).not.toBeInTheDocument();
    expect(screen.getAllByText(/-ok$/, { selector: 'p' })).toHaveLength(1);
  });

  it('offers to run a failed state again', async () => {
    const from = { __id__: 'nginx', __sls__: 'web' };
    vi.mocked(apiClient.get).mockResolvedValue({
      data: {
        id: 'web1',
        jid: '1',
        fun: 'state.apply',
        success: false,
        return: {
          'pkg_|-nginx_|-nginx_|-installed': { result: false, changes: {}, ...from },
          'service_|-ssh_|-ssh_|-running': { result: true, changes: {}, ...from },
        },
      },
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/conformity/web1']}>
          <Routes>
            <Route path="/conformity/:id" element={<ConformityDetailsView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );
    await userEvent.click(await screen.findByText('ssh', { selector: 'p' }));
    expect(screen.queryByRole('link', { name: 'Run this state' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByText('nginx', { selector: 'p' }));
    expect(screen.getByRole('link', { name: 'Run this state' })).toHaveAttribute(
      'href',
      '/run?tgt=web1&tgt_type=list&fun=state.sls_id&args=nginx%2Cweb'
    );
  });

  it('shows why a highstate failed to run', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({
      data: {
        id: 'web1',
        jid: '1',
        fun: 'state.highstate',
        return: ['Rendering SLS "base:web" failed'],
        success: false,
      },
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/conformity/web1']}>
          <Routes>
            <Route path="/conformity/:id" element={<ConformityDetailsView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );
    expect(await screen.findByText(/The highstate failed to run/)).toBeVisible();
    expect(screen.getByText(/Rendering SLS "base:web" failed/)).toBeVisible();
    expect(screen.getByText('Failed to run')).toBeVisible();
    expect(screen.queryByRole('group', { name: 'Show states' })).not.toBeInTheDocument();
  });

  it('counts the states that it lists, and goes back to the last filter', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({
      data: {
        id: 'web1',
        jid: '1',
        fun: 'state.apply',
        return: {
          'cmd_|-second_|-a_|-run': { result: true, changes: { pid: 1 }, __run_num__: 1 },
          'cmd_|-first_|-b_|-run': { result: true, changes: {}, __run_num__: 0 },
          'cmd_|-third_|-c_|-run': { result: null, changes: {}, __run_num__: 2 },
        },
        success: true,
      },
    });
    const router = createMemoryRouter(
      [{ path: '/conformity/:id', element: <ConformityDetailsView /> }],
      { initialEntries: ['/conformity/web1'] }
    );
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    );
    expect(await screen.findByText('Conforming')).toBeVisible();
    const states = () =>
      screen.queryAllByText(/^(first|second|third)$/, { selector: 'p' }).map((p) => p.textContent);
    expect(states()).toEqual(['first', 'second', 'third']);
    expect(screen.getAllByRole('button', { name: /: \d+$/ }).map((b) => b.textContent)).toEqual([
      'All: 3',
      'Succeeded: 2',
      'Failed: 0',
      'Changed: 1',
      'Unchanged: 1',
      'Would change: 1',
    ]);

    await userEvent.click(screen.getByRole('button', { name: 'Changed: 1' }));
    expect(states()).toEqual(['second']);
    await userEvent.click(screen.getByRole('button', { name: 'Failed: 0' }));
    expect(screen.getByText('No states match.')).toBeVisible();
    await act(() => router.navigate(-1));
    expect(states()).toEqual(['second']);
    await userEvent.click(screen.getByRole('button', { name: 'Changed: 1' }));
    expect(router.state.location.search).toBe('');
  });
});
