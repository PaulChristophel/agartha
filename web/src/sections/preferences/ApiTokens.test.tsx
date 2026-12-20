import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import ApiTokens from './ApiTokens.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { is_superuser: false } }),
}));

const show = (limits: { max_days: number; default_days: number }) => {
  mocks.get.mockImplementation((url: string) =>
    Promise.resolve({ data: url.endsWith('/limits') ? limits : [] })
  );
  mocks.post.mockResolvedValue({ data: { id: 1, name: 'CI', token: 'agt_secret' } });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ApiTokens />
    </QueryClientProvider>
  );
};

it('offers lifetimes within the limit, starting with the suggested one', async () => {
  show({ max_days: 60, default_days: 14 });
  await waitFor(() => expect(screen.getByRole('combobox')).toHaveTextContent('14 days'));
  await userEvent.click(screen.getByRole('combobox'));
  const offered = screen.getAllByRole('option').map((option) => option.textContent);
  expect(offered).toEqual(['A week', '14 days', '30 days', '60 days', 'Other…']);
});

it('takes another number of days, but no more than the limit', async () => {
  show({ max_days: 60, default_days: 30 });
  await userEvent.type(screen.getByLabelText('Name'), 'CI');
  await waitFor(() => expect(screen.getByRole('combobox')).toHaveTextContent('30 days'));
  await userEvent.click(screen.getByRole('combobox'));
  await userEvent.click(screen.getByRole('option', { name: 'Other…' }));
  const create = screen.getByRole('button', { name: 'Create token' });
  await userEvent.type(screen.getByLabelText('Days'), '61');
  expect(create).toBeDisabled();
  await userEvent.clear(screen.getByLabelText('Days'));
  await userEvent.type(screen.getByLabelText('Days'), '45');
  await userEvent.click(create);
  expect(mocks.post).toHaveBeenCalledWith('/api/v1/tokens', { name: 'CI', days: 45 });
});

it('offers no end only when the server allows it', async () => {
  show({ max_days: 0, default_days: 0 });
  await waitFor(() => expect(screen.getByRole('combobox')).toHaveTextContent('No end'));
});
