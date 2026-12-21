import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { PlaybookInput } from 'src/hooks/playbooks/usePlaybooks.ts';

import SourceDialog from './SourceDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: true }),
  useCredentials: () => ({
    data: [
      { id: 3, name: 'DB password', kind: 'secret_variables' },
      { id: 4, name: 'Deploy token', kind: 'git_token' },
    ],
  }),
}));

it('creates a playbook that follows a repository, and only once', async () => {
  const user = userEvent.setup();
  const onSaved = vi.fn();
  mocks.post.mockImplementation(async (url: string) => ({
    data: url.endsWith('/git')
      ? {
          url: 'https://git.example/a/b',
          ref: 'main',
          folder: 'plays',
          name: 'plays',
          content: 'c',
          archive: 'zip',
          entry: 'site.yml',
          entries: ['site.yml', 'other.yml'],
          files: ['site.yml', 'other.yml'],
          commit: '0123456789abcdef',
          every: 15,
        }
      : { id: 7 },
  }));
  mocks.put.mockRejectedValueOnce(new Error('refused')).mockResolvedValue({ data: { id: 7 } });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SourceDialog
        draft={{ name: '', description: 'd', shared: true } as PlaybookInput}
        onSaved={onSaved}
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  );
  await user.type(
    screen.getByRole('textbox', { name: /Address/ }),
    'https://git.example/a/b/tree/main/plays'
  );
  await user.click(screen.getByRole('combobox', { name: 'Access token' }));
  expect(screen.queryByRole('option', { name: 'DB password' })).not.toBeInTheDocument();
  await user.click(screen.getByRole('option', { name: 'Deploy token' }));
  await user.click(screen.getByRole('button', { name: 'Look up' }));

  await user.click(await screen.findByRole('combobox', { name: 'Playbook' }));
  await user.click(screen.getByRole('option', { name: 'other.yml' }));
  expect(screen.getByLabelText('Look for new commits every 15 minutes')).toBeChecked();
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  expect(await screen.findByText('refused')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  await waitFor(() => expect(onSaved).toHaveBeenCalledWith({ id: 7 }));

  expect(mocks.post).toHaveBeenCalledTimes(2);
  expect(mocks.post).toHaveBeenLastCalledWith(
    '/api/v1/playbooks',
    expect.objectContaining({ name: 'plays', description: 'd', shared: true, archive: 'zip' })
  );
  expect(mocks.put).toHaveBeenLastCalledWith('/api/v1/playbooks/7/source', {
    url: 'https://git.example/a/b',
    ref: 'main',
    folder: 'plays',
    credential_id: 4,
    entry: 'other.yml',
    automatic: true,
  });
});
