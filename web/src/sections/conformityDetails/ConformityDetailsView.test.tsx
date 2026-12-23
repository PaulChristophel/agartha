import React from 'react';
import { it, vi, expect, describe } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { Link, Route, Routes, MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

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
    expect(screen.queryByText('Succeeded:')).not.toBeInTheDocument();
  });
});
