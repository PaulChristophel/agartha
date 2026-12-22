import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import CredentialTypes from './CredentialTypes.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const used = {
  id: 4,
  name: 'Example API',
  description: 'For the example service',
  fields: [
    { id: 'token', label: 'Token', help: '', secret: true, multiline: false, optional: false },
  ],
  injectors: { variables: { api_token: '{{ token }}' }, environment: {}, files: {} },
  credentials: 2,
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.get.mockResolvedValue({ data: [used] });
  mocks.post.mockResolvedValue({ data: {} });
});

const show = () =>
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <CredentialTypes />
      </QueryClientProvider>
    </MemoryRouter>
  );

it('lists types and defines new ones', async () => {
  const user = userEvent.setup();
  show();
  expect(await screen.findByText('Sets variables api_token.')).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: 'New type' }));
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'Other API');
  await user.click(screen.getByRole('button', { name: 'Add field' }));
  const ids = screen.getAllByRole('textbox', { name: /^ID/ });
  await user.type(ids[1]!, 'url');
  await user.type(screen.getAllByRole('textbox', { name: /^Label/ })[1]!, 'Address');
  await user.click(screen.getAllByRole('checkbox', { name: 'Secret' })[1]!);
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  expect(mocks.post.mock.calls[0]).toEqual([
    '/api/v1/credential-types',
    {
      name: 'Other API',
      description: '',
      fields: [
        { id: 'token', label: 'Token', help: '', secret: true, multiline: false, optional: false },
        { id: 'url', label: 'Address', help: '', secret: false, multiline: false, optional: false },
      ],
      injectors: {
        variables: { example_url: '{{ url }}' },
        environment: { EXAMPLE_TOKEN: '{{ token }}' },
        files: { example_config_file: '[example]\ntoken = {{ token }}\n' },
      },
    },
  ]);
});
