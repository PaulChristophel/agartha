import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import ConformityDetailsView from './ConformityDetailsView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', async (load) => ({
  ...(await load<object>()),
  apiClient: { get: mocks.get },
}));

const show = (returned: unknown, search = '') => {
  mocks.get.mockResolvedValue({
    data: {
      id: 'web1',
      jid: '1',
      fun: 'state.apply',
      return: returned,
      full_ret: { id: 'web1', jid: '1', fun: 'state.apply', return: returned },
    },
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[`/minion/web1${search}`]}>
        <Routes>
          <Route path="/minion/:id" element={<ConformityDetailsView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
};

describe('the HighState tab', () => {
  beforeEach(() => {
    mocks.get.mockReset();
  });

  it('filters the states, and can show the full output', async () => {
    show(
      {
        'cmd_|-good_|-a_|-run': { result: true, changes: {} },
        'cmd_|-bad_|-b_|-run': { result: false, changes: {} },
      },
      '?tab=highstate&filter=failed'
    );
    const user = userEvent.setup();
    expect(await screen.findByText('bad', { selector: 'p' })).toBeInTheDocument();
    expect(screen.queryByText('good', { selector: 'p' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'All: 2' }));
    expect(screen.getByText('good', { selector: 'p' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Show full output' }));
    expect(screen.getByText(/Summary for web1/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Show states' }));
    expect(screen.getByText('good', { selector: 'p' })).toBeInTheDocument();
  });

  it('shows the errors of a highstate that failed to run', async () => {
    show(['Rendering SLS "base:web" failed']);
    expect(await screen.findByText(/The highstate failed to run/)).toBeInTheDocument();
    expect(screen.getByText(/Rendering SLS "base:web" failed/)).toBeInTheDocument();
  });
});
