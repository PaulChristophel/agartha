import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { DEVICES } from 'src/hooks/inventories/useInventories.ts';

import PluginDialog from './PluginDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: false }),
  useCredentials: () => ({ data: [] }),
}));

it('looks devices up and creates a list that follows the plugin', async () => {
  const user = userEvent.setup();
  const onSaved = vi.fn();
  const devices = { devices: [{ name: 'pi1' }] };
  mocks.post.mockImplementation(async (url: string) => ({
    data: { id: url.endsWith('/lookup') ? 5 : 7 },
  }));
  mocks.get.mockResolvedValueOnce({ data: { done: false } }).mockResolvedValue({
    data: { done: true, devices, warnings: [], left_out: ['ansible_password'], automatic: true },
  });
  mocks.put.mockResolvedValue({ data: { id: 7 } });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <PluginDialog
        draft={{
          name: 'Lab',
          description: '',
          tgt: '',
          tgtType: DEVICES,
          shared: false,
          teams: [],
        }}
        onSaved={onSaved}
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  );
  await user.click(screen.getByRole('combobox', { name: 'Start with an example' }));
  await user.click(screen.getByRole('option', { name: 'NetBox' }));
  await user.type(screen.getByRole('textbox', { name: /Runner/ }), 'runner1');
  await user.click(screen.getByRole('button', { name: 'Look up' }));
  expect(await screen.findByText(/Found 1 device/, {}, { timeout: 4000 })).toBeVisible();
  expect(screen.getByText(/ansible_password/)).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  await waitFor(() => expect(onSaved).toHaveBeenCalled());
  expect(mocks.post).toHaveBeenLastCalledWith(
    '/api/v1/inventories',
    expect.objectContaining({ name: 'Lab', tgt: 'runner1', devices })
  );
  expect(mocks.put).toHaveBeenCalledWith(
    '/api/v1/inventories/7/source',
    expect.objectContaining({
      config: expect.stringContaining('nb_inventory') as string,
      runner: 'runner1',
      devices,
      automatic: true,
      minutes: 60,
    })
  );
});
