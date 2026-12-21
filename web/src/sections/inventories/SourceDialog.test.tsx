import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { DEVICES } from 'src/hooks/inventories/useInventories.ts';

import SourceDialog from './SourceDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: false }),
  useCredentials: () => ({ data: [] }),
}));

it('creates a device list that follows a repository, and only once', async () => {
  const user = userEvent.setup();
  const onSaved = vi.fn();
  const answer = {
    url: 'https://git.example/a/b',
    ref: '',
    file: '',
    files: ['site.yml', 'prod/pis.ini'],
    devices: null,
    warnings: [],
    key_files: [],
    commit: '0123456789abcdef',
    every: 15,
    host_key: '',
    fingerprint: '',
  };
  mocks.post.mockImplementation(async (url: string, body: { file?: string }) => {
    if (!url.endsWith('/git')) return { data: { id: 7 } };
    if (!body.file) return { data: answer };
    const variables = { ansible_ssh_private_key_file: '/keys/pi' };
    return {
      data: {
        ...answer,
        file: body.file,
        devices: { devices: [{ name: 'pi1', variables }] },
        key_files: ['/keys/pi'],
        warnings: ['Left out token.'],
      },
    };
  });
  mocks.put.mockRejectedValueOnce(new Error('refused')).mockResolvedValue({ data: { id: 7 } });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SourceDialog
        draft={{ name: '', description: 'd', tgt: '', tgtType: DEVICES, shared: true, teams: [] }}
        onSaved={onSaved}
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  );
  await user.type(screen.getByRole('textbox', { name: /Address/ }), 'https://git.example/a/b');
  await user.click(screen.getByRole('button', { name: 'Look up' }));
  expect(await screen.findByText(/No file looks like/)).toBeVisible();
  await user.click(screen.getByRole('combobox', { name: 'Inventory file' }));
  await user.click(screen.getByRole('option', { name: 'prod/pis.ini' }));
  await user.click(screen.getByRole('button', { name: 'Look up' }));
  expect(await screen.findByText(/Found 1 device in prod\/pis.ini/)).toBeVisible();
  expect(screen.getByText('Left out token.')).toBeVisible();
  expect(screen.getByRole('button', { name: 'Follow' })).toBeDisabled();
  await user.type(screen.getByRole('textbox', { name: /Name/ }), 'Pis');
  await user.type(screen.getByRole('textbox', { name: /Runner/ }), 'runner1');
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  expect(await screen.findByText('refused')).toBeVisible();
  await user.click(screen.getByRole('radio', { name: /Keep the paths/ }));
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  await waitFor(() => expect(onSaved).toHaveBeenCalledWith({ id: 7 }));

  expect(mocks.post).toHaveBeenCalledTimes(3);
  expect(mocks.post).toHaveBeenLastCalledWith(
    '/api/v1/inventories',
    expect.objectContaining({
      name: 'Pis',
      tgt: 'runner1',
      devices: { devices: [{ name: 'pi1', variables: {} }] },
    })
  );
  expect(mocks.put).toHaveBeenLastCalledWith('/api/v1/inventories/7/source', {
    url: 'https://git.example/a/b',
    ref: '',
    file: 'prod/pis.ini',
    credential_id: null,
    host_key: '',
    keep_key_files: true,
    automatic: true,
  });
});
