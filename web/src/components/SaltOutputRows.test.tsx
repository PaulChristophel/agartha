import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import EventRow from 'src/sections/events/Row.tsx';
import ReturnRow from 'src/sections/returns/Row.tsx';
import ConformityRow from 'src/sections/conformity/Row.tsx';

const api = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: api, isApiError: () => false }));

const alter_time = '2026-12-19T10:00:00Z';
const states = {
  'pkg_|-nginx_|-nginx_|-installed': { __run_num__: 0, result: true, comment: 'ok', changes: {} },
};

const expand = async (row: React.ReactNode) => {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: 0, retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <table>
          <tbody>{row}</tbody>
        </table>
      </MemoryRouter>
    </QueryClientProvider>
  );
  await userEvent.setup().click(screen.getByRole('button', { name: 'expand row' }));
  const format = await screen.findByRole('group', { name: 'Output format' });
  return within(format.parentElement!.parentElement!);
};

describe('expandable rows', () => {
  beforeEach(() => api.get.mockReset());

  it('shows a return, including one that is false', async () => {
    api.get.mockResolvedValue({ data: { return: false } });
    const output = await expand(
      <ReturnRow
        row={{ alter_time, id: 'web1', jid: '1', fun: 'file.file_exists', success: true }}
      />
    );
    expect(output.getByText('web1')).toBeInTheDocument();
    expect(output.getByText('False')).toBeInTheDocument();
  });

  it('shows the data of an event', async () => {
    api.get.mockResolvedValue({ data: { data: { minions: ['web1'] } } });
    const output = await expand(<EventRow row={{ id: 1, tag: 'tag', alter_time }} />);
    expect(output.getByText('- web1')).toBeInTheDocument();
  });

  it('shows the state run of a conformity entry', async () => {
    api.get.mockResolvedValue({ data: { return: states } });
    const output = await expand(
      <ConformityRow
        row={{
          alter_time,
          id: 'web1',
          true_count: 1,
          false_count: 0,
          changed_count: 0,
          unchanged_count: 1,
          success: true,
          status: 'conforming',
        }}
      />
    );
    expect(output.getByText(/Summary for web1/)).toBeInTheDocument();
  });
});
