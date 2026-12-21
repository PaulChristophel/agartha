import React from 'react';
import { it, vi, expect, describe } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { Link, Route, Routes, MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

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
});
