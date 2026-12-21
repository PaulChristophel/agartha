import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { PlaybookInput, PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isSSH } from '../git/isSSH.ts';
import SourceDialog from './SourceDialog.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/hooks/credentials/useCredentials.ts', () => ({
  useCredentialStatus: () => ({ data: true }),
  useCredentials: () => ({
    data: [
      { id: 3, name: 'DB password', kind: 'secret_variables' },
      { id: 4, name: 'Deploy token', kind: 'git_token' },
      { id: 5, name: 'Deploy key', kind: 'ssh_key' },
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
          host_key: '',
          fingerprint: '',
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
    host_key: '',
    entry: 'other.yml',
    automatic: true,
  });
});

it('asks to check the key of an SSH server', async () => {
  const user = userEvent.setup();
  mocks.put.mockResolvedValue({ data: { id: 7 } });
  mocks.post.mockResolvedValue({
    data: {
      url: 'git@git.example:a/b.git',
      ref: '',
      folder: '',
      name: 'b',
      entry: 'site.yml',
      entries: ['site.yml'],
      commit: 'c',
      every: 0,
      host_key: 'ssh-ed25519 KEY',
      fingerprint: 'ssh-ed25519 SHA256:abc',
    },
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SourceDialog
        playbook={{ id: 7, name: 'p' } as PlaybookDetail}
        draft={{ name: 'p' } as PlaybookInput}
        onSaved={vi.fn()}
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  );
  await user.click(screen.getByRole('combobox', { name: 'Access token' }));
  await user.click(screen.getByRole('option', { name: 'Deploy token' }));
  await user.type(screen.getByRole('textbox', { name: /Address/ }), 'git@git.example:a/b.git');
  await user.click(screen.getByRole('combobox', { name: 'SSH key' }));
  expect(screen.queryByRole('option', { name: 'Deploy token' })).not.toBeInTheDocument();
  await user.click(screen.getByRole('option', { name: 'Deploy key' }));
  await user.click(screen.getByRole('button', { name: 'Look up' }));
  expect(await screen.findByText('ssh-ed25519 SHA256:abc')).toBeVisible();
  expect(screen.getByRole('button', { name: 'Follow' })).toBeDisabled();
  await user.click(screen.getByRole('checkbox', { name: 'The fingerprint is right' }));
  await user.click(screen.getByRole('button', { name: 'Follow' }));
  await waitFor(() =>
    expect(mocks.put).toHaveBeenLastCalledWith(
      '/api/v1/playbooks/7/source',
      expect.objectContaining({ host_key: 'ssh-ed25519 KEY', credential_id: 5, automatic: false })
    )
  );
});

it('tells SSH addresses from others', () => {
  expect(['git@h:a/b', 'h:a', 'ssh://git@h/a', ' git@h:a'].map(isSSH)).toEqual(Array(4).fill(true));
  expect(['https://h/a', 'https://h:8443/a', '', 'h/a:b'].map(isSSH)).toEqual([
    false,
    false,
    false,
    false,
  ]);
});
