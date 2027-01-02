import { zipSync, strToU8 } from 'fflate';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { TreeView, TreesView } from './index.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('../run/PillarEditor.tsx', () => ({
  default: ({
    value,
    readOnly,
    onChange,
  }: {
    value: string;
    readOnly?: boolean;
    onChange: (value: string) => void;
  }) => (
    <textarea
      aria-label="Editor"
      value={value}
      readOnly={readOnly}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
}));

const stored = {
  id: 3,
  kind: 'states',
  name: 'web',
  saltenv: 'base',
  description: '',
  served: true,
  shared: false,
  teams: [],
  minions: [],
  inventories: [],
  owner: 'me',
  editable: true,
  manageable: true,
  version: 1,
  content_version: 1,
  archive: '',
  files: [],
  created_at: '2027-01-01T00:00:00Z',
  updated_at: '2027-01-01T00:00:00Z',
};

const show = (path: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/states" element={<TreesView kind="states" />} />
          <Route path="/pillar" element={<TreesView kind="pillar" />} />
          <Route path="/states/:id" element={<TreeView kind="states" />} />
          <Route path="/pillar/:id" element={<TreeView kind="pillar" />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );

describe('the files of the Salt master', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/file')
        ? [
            { path: '/srv/a/web/init.sls', content: 'first' },
            { path: '/srv/b/web/init.sls', content: 'second' },
          ]
        : [
            { saltenv: 'base', path: '/srv/a', files: ['top.sls', 'web/init.sls'] },
            { saltenv: 'base', path: '/srv/b', files: ['web/init.sls'] },
          ],
    }));
  });

  it('opens folders and files, and tells which copy Salt uses', async () => {
    const user = userEvent.setup();
    show('/states');
    await user.click(await screen.findByRole('link', { name: 'web/' }));
    await user.click(await screen.findByRole('link', { name: 'init.sls' }));
    const editors = await screen.findAllByLabelText('Editor');
    expect(editors.map((editor) => (editor as HTMLTextAreaElement).value)).toEqual([
      'first',
      'second',
    ]);
    expect(editors[0]).toHaveAttribute('readonly');
    expect(screen.getByText(/Salt doesn’t use what follows/)).toBeVisible();
    expect(mocks.get).toHaveBeenLastCalledWith(
      '/api/v1/netapi/roots/states/file',
      expect.objectContaining({ params: { saltenv: 'base', path: 'web/init.sls' } })
    );
  });

  it('finds files in all folders', async () => {
    const user = userEvent.setup();
    show('/states');
    await user.type(await screen.findByLabelText('Find files'), 'INIT');
    const list = screen.getByRole('list', { name: 'Files' });
    expect(within(list).getAllByRole('link')).toHaveLength(1);
    expect(within(list).getByRole('link', { name: 'web/init.sls' })).toBeVisible();
  });

  it.each([
    ['states', true],
    ['pillar', false],
  ])('names links as a reason why a file of %s is missing: %s', async (kind, links) => {
    mocks.get.mockResolvedValue({ data: [] });
    show(`/${kind}?saltenv=base&file=top.sls`);
    const message = await screen.findByText(/Salt didn’t return this file/);
    expect(/symbolic link/.test(message.textContent)).toBe(links);
  });

  it('says why Salt refused', async () => {
    mocks.get.mockRejectedValue(new Error('It needs the wheel function file_roots.list_roots.'));
    show('/states');
    expect(await screen.findByText(/It needs the wheel function/)).toBeVisible();
  });
});

describe('written states and pillar', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockResolvedValue({ data: [] });
    mocks.post.mockResolvedValue({ data: stored });
  });

  it('saves states with a file that isn’t text', async () => {
    const user = userEvent.setup();
    show('/states/new');
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await user.type(screen.getByRole('textbox', { name: /^Name/ }), 'web');
    await user.upload(
      screen.getByLabelText('Files to upload'),
      new File([new Uint8Array([0x89, 0, 0xff])], 'logo.png')
    );
    expect(await screen.findByLabelText('Folder')).toHaveValue('files');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText(/This file isn’t text/)).toBeVisible();
    expect(screen.getByText('salt://agartha_states/web/files/logo.png')).toBeVisible();
    await user.click(screen.getByLabelText('Offer to the Salt master'));
    await user.click(save);
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/salt_trees',
      expect.objectContaining({
        kind: 'states',
        name: 'web',
        served: true,
        changes: { 'init.sls': expect.stringContaining('/etc/motd') },
        uploads: { 'files/logo.png': 'iQD/' },
      })
    );
  });

  it('copies states to another environment', async () => {
    const user = userEvent.setup();
    const zip = zipSync({ 'init.sls': strToU8('a'), 'a.bin': new Uint8Array([0x89, 0, 0xff]) });
    const tree = {
      ...stored,
      files: ['a.bin', 'init.sls'],
      archive: btoa(String.fromCharCode(...zip)),
    };
    mocks.get.mockImplementation(async (url: string) => ({ data: url.endsWith('/3') ? tree : [] }));
    show('/states/3');
    await user.click(await screen.findByRole('button', { name: 'Copy to another environment' }));
    expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveValue('web');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.type(screen.getByRole('textbox', { name: /^Environment/ }), 'prod');
    await user.type(screen.getByLabelText('Part of the highstate of'), 'web*{Enter}');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post.mock.calls[0][1]).toMatchObject({
      name: 'web',
      saltenv: 'prod',
      served: false,
      minions: ['web*'],
      changes: { 'init.sls': 'a' },
      uploads: { 'a.bin': 'iQD/' },
    });
  });

  it('chooses minions by grain and inventory', async () => {
    const user = userEvent.setup();
    const inventory = { id: 4, name: 'Web servers', tgt: 'web*', tgtType: 'glob' };
    mocks.get.mockResolvedValue({
      data: [inventory, { ...inventory, id: 5, name: 'Lobby', tgtType: 'devices' }],
    });
    show('/pillar/new');
    await user.type(screen.getByRole('textbox', { name: /^Name/ }), 'web');
    await user.clear(screen.getByRole('textbox', { name: /^Environment/ }));
    await user.type(screen.getByRole('textbox', { name: /^Environment/ }), 'dev');
    await user.click(screen.getByRole('combobox', { name: 'Match by' }));
    await user.click(screen.getByRole('option', { name: 'Grain' }));
    await user.type(screen.getByLabelText('Minions'), 'os:Ubuntu{Enter}');
    await user.click(screen.getByLabelText('Inventories'));
    expect(screen.queryByRole('option', { name: 'Lobby' })).toBeNull();
    await user.click(await screen.findByRole('option', { name: 'Web servers' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post.mock.calls[0][1]).toMatchObject({
      saltenv: 'dev',
      minions: ['G@os:Ubuntu'],
      inventories: [4],
    });
  });

  it('tells when an inventory has another target than Salt uses', async () => {
    const user = userEvent.setup();
    const use = { id: 4, name: 'Web servers', tgt: 'web*', tgtType: 'glob', state: 'changed' };
    const tree = { ...stored, inventories: [use] };
    mocks.get.mockImplementation(async (url: string) => ({ data: url.endsWith('/3') ? tree : [] }));
    mocks.put.mockResolvedValue({ data: { ...tree, inventories: [{ ...use, state: 'current' }] } });
    show('/states/3');
    expect(await screen.findByText(/Web servers changed/)).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByText(/Web servers changed/)).toBeNull());
    expect(mocks.put.mock.calls[0][1]).toMatchObject({ inventories: [4] });
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('saves pillar for the minions that were typed', async () => {
    const user = userEvent.setup();
    show('/pillar/new');
    await user.type(screen.getByRole('textbox', { name: /^Name/ }), 'web');
    await user.type(screen.getByLabelText('Minions'), 'web*{Enter}db1');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post.mock.calls[0][1]).toMatchObject({
      kind: 'pillar',
      minions: ['web*', 'db1'],
      served: false,
      changes: { 'init.sls': 'port: 8080\n' },
    });
  });
});
