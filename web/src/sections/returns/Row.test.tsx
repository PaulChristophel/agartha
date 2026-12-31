import { it, vi, expect } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import Row from './Row.tsx';

const api = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: api, isApiError: () => false }));

it('explains a return with pillar that Salt hides', async () => {
  api.get.mockResolvedValue({ data: { fun: 'pillar.items', return: null, pillar_hidden: true } });
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <table>
          <tbody>
            <Row
              row={{
                alter_time: '2026-12-19T17:20:41Z',
                jid: '7',
                id: 'web1',
                fun: 'pillar.items',
              }}
            />
          </tbody>
        </table>
      </QueryClientProvider>
    </MemoryRouter>
  );
  await userEvent.click(screen.getByRole('button', { name: 'expand row' }));
  expect(await screen.findByText(/contains pillar that Salt doesn’t let you read/)).toBeVisible();
  expect(screen.getByRole('link', { name: 'Why?' })).toHaveAttribute(
    'href',
    '/help/permissions#why-is-pillar-hidden'
  );
});
