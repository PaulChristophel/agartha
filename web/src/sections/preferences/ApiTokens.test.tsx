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
    Promise.resolve({
      data: url.endsWith('/limits')
        ? limits
        : url.endsWith('/saved_jobs')
          ? [
              { id: 3, name: 'Deploy' },
              { id: 5, name: 'Patch' },
            ]
          : [],
    })
  );
  mocks.post.mockResolvedValue({
    data: { id: 1, name: 'CI', token: 'agt_secret', access: 'run', saved_job_ids: [5] },
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ApiTokens />
    </QueryClientProvider>
  );
};

const lifetime = () => screen.getByRole('combobox', { name: 'Expires after' });

it('offers lifetimes within the limit, starting with the suggested one', async () => {
  show({ max_days: 60, default_days: 14 });
  await waitFor(() => expect(lifetime()).toHaveTextContent('14 days'));
  await userEvent.click(lifetime());
  const offered = screen.getAllByRole('option').map((option) => option.textContent);
  expect(offered).toEqual(['A week', '14 days', '30 days', '60 days', 'Other…']);
});

it('takes another number of days, but no more than the limit', async () => {
  show({ max_days: 60, default_days: 30 });
  await userEvent.type(screen.getByLabelText('Name'), 'CI');
  await waitFor(() => expect(lifetime()).toHaveTextContent('30 days'));
  await userEvent.click(lifetime());
  await userEvent.click(screen.getByRole('option', { name: 'Other…' }));
  const create = screen.getByRole('button', { name: 'Create token' });
  await userEvent.type(screen.getByLabelText('Days'), '61');
  expect(create).toBeDisabled();
  await userEvent.clear(screen.getByLabelText('Days'));
  await userEvent.type(screen.getByLabelText('Days'), '45');
  await userEvent.click(create);
  expect(mocks.post).toHaveBeenCalledWith('/api/v1/tokens', {
    name: 'CI',
    days: 45,
    access: 'run',
    saved_job_ids: [],
    pillar: false,
  });
});

it('offers no end only when the server allows it', async () => {
  show({ max_days: 0, default_days: 0 });
  await waitFor(() => expect(lifetime()).toHaveTextContent('No end'));
});

it('limits a token to chosen jobs', async () => {
  show({ max_days: 60, default_days: 30 });
  await waitFor(() => expect(lifetime()).toHaveTextContent('30 days'));
  await userEvent.type(screen.getByLabelText('Name'), 'CI');
  await userEvent.click(screen.getByRole('combobox', { name: 'Can' }));
  await userEvent.click(screen.getByRole('option', { name: 'Run and follow chosen jobs' }));
  const create = screen.getByRole('button', { name: 'Create token' });
  expect(create).toBeDisabled();
  await userEvent.click(screen.getByRole('combobox', { name: 'Saved jobs' }));
  await userEvent.click(await screen.findByRole('option', { name: 'Patch' }));
  await userEvent.click(create);
  expect(mocks.post).toHaveBeenCalledWith('/api/v1/tokens', {
    name: 'CI',
    days: 30,
    access: 'run',
    saved_job_ids: [5],
    pillar: false,
  });
  expect(await screen.findByText(/run the chosen saved jobs/)).toBeInTheDocument();
});

it('reads pillar only when that is ticked', async () => {
  show({ max_days: 60, default_days: 30 });
  await waitFor(() => expect(lifetime()).toHaveTextContent('30 days'));
  await userEvent.type(screen.getByLabelText('Name'), 'Monitoring');
  expect(screen.queryByRole('checkbox', { name: /Include pillar/ })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('combobox', { name: 'Can' }));
  await userEvent.click(screen.getByRole('option', { name: 'Only read' }));
  const pillar = screen.getByRole('checkbox', { name: /Include pillar/ });
  expect(pillar).not.toBeChecked();
  await userEvent.click(pillar);
  await userEvent.click(screen.getByRole('button', { name: 'Create token' }));
  expect(mocks.post).toHaveBeenLastCalledWith(
    '/api/v1/tokens',
    expect.objectContaining({ access: 'read', pillar: true })
  );
});
