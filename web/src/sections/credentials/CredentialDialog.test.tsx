import { it, vi, expect, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { Credential } from 'src/hooks/credentials/useCredentials.ts';

import CredentialDialog from './CredentialDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const store = { id: 3, name: 'Team vault', kind: 'hashicorp_vault', variables: [] };
const apiType = {
  id: 7,
  name: 'Example API',
  description: 'For the example service.',
  fields: [
    { id: 'url', label: 'Address', help: '', secret: false, multiline: false, optional: false },
    { id: 'token', label: 'Token', help: '', secret: true, multiline: false, optional: false },
  ],
  injectors: {
    variables: { api_url: '{{ url }}' },
    environment: { API_TOKEN: '{{ token }}' },
    files: {},
  },
  credentials: 0,
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.get.mockImplementation(async (url: string) => {
    if (url.endsWith('/status')) {
      return { data: { enabled: true, store_hosts: ['vault.example:8200'] } };
    }
    if (url.endsWith('/credential-types')) return { data: [apiType] };
    return { data: url.endsWith('/credentials') ? [store] : [] };
  });
  mocks.post.mockResolvedValue({ data: {} });
  mocks.put.mockResolvedValue({ data: {} });
});

const show = (credential?: Credential) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <CredentialDialog credential={credential} onClose={vi.fn()} />
    </QueryClientProvider>
  );

it('refers to secrets in a store', async () => {
  const user = userEvent.setup();
  show();
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'DB');
  await user.click(await screen.findByRole('combobox', { name: 'Secret' }));
  await user.click(screen.getByRole('option', { name: 'From Team vault' }));
  const field = screen.getByRole('textbox', { name: /Variables and where/ });
  await user.type(field, 'db_password');
  expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  await user.type(field, ': secret/web/db#password');
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  const input = mocks.post.mock.calls[0]?.[1] as Record<string, unknown>;
  expect(input).toMatchObject({
    kind: 'secret_variables',
    store_id: 3,
    references: { db_password: 'secret/web/db#password' },
  });
  expect(input.secret).toBeUndefined();
});

it('asks for the secret ID again when the address changes', async () => {
  const user = userEvent.setup();
  const settings = {
    address: 'https://vault.example:8200',
    namespace: '',
    auth: 'approle',
    role_id: 'r',
    mount: 'approle',
  };
  show({ ...store, description: '', username: '', settings } as unknown as Credential);
  const save = screen.getByRole('button', { name: 'Save' });
  expect(save).toBeEnabled();
  await user.type(screen.getByRole('textbox', { name: /Address/ }), '/x');
  expect(save).toBeDisabled();
  await user.type(screen.getByLabelText(/Secret ID/), 's');
  await user.click(save);
  await waitFor(() =>
    expect(mocks.put).toHaveBeenCalledWith(
      '/api/v1/credentials/3',
      expect.objectContaining({
        secret: { token: 's' },
        settings: { ...settings, address: 'https://vault.example:8200/x' },
      })
    )
  );
});

it('stores a credential of a custom type', async () => {
  const user = userEvent.setup();
  show();
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'API');
  await user.click(screen.getByRole('combobox', { name: 'Kind' }));
  await user.click(await screen.findByRole('option', { name: 'Example API' }));
  expect(
    screen.getByText('Sets variables api_url; environment variables API_TOKEN.')
  ).toBeInTheDocument();
  await user.type(screen.getByRole('textbox', { name: /Address/ }), 'https://api');
  expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  await user.type(screen.getByLabelText(/^Token/), 'abc');
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  expect(mocks.post.mock.calls[0]?.[1]).toMatchObject({
    kind: 'custom',
    type_id: 7,
    inputs: { url: 'https://api' },
    secret: { fields: { token: 'abc' } },
  });
});

it('keeps the stored secrets of a custom credential', async () => {
  const user = userEvent.setup();
  show({
    id: 9,
    name: 'API',
    kind: 'custom',
    type_id: 7,
    type_name: 'Example API',
    inputs: { url: 'https://api' },
    variables: ['api_url'],
    description: '',
    username: '',
  } as unknown as Credential);
  const save = await screen.findByRole('button', { name: 'Save' });
  await waitFor(() => expect(save).toBeEnabled());
  await user.click(save);
  await waitFor(() =>
    expect(mocks.put).toHaveBeenCalledWith(
      '/api/v1/credentials/9',
      expect.objectContaining({ inputs: { url: 'https://api' }, secret: { fields: {} } })
    )
  );
});

it('signs in to AWS Secrets Manager', async () => {
  const user = userEvent.setup();
  show();
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'AWS');
  await user.click(screen.getByRole('combobox', { name: 'Kind' }));
  await user.click(await screen.findByRole('option', { name: 'Sign-in to AWS Secrets Manager' }));
  await user.type(screen.getByRole('textbox', { name: /Region/ }), 'eu-central-1');
  await user.type(screen.getByRole('textbox', { name: /Access key ID/ }), 'AKIAEXAMPLE0000000');
  await user.type(screen.getByLabelText(/Secret access key/), 'k');
  await user.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() => expect(mocks.post).toHaveBeenCalled());
  expect(mocks.post.mock.calls[0]?.[1]).toMatchObject({
    kind: 'aws_secrets_manager',
    secret: { token: 'k' },
    settings: { region: 'eu-central-1', access_key_id: 'AKIAEXAMPLE0000000', address: '' },
  });
});
