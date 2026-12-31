import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { reachesAll } from 'src/hooks/teams/useTeams.ts';

import TeamsView from './TeamsView.tsx';
import SharingFields from './SharingFields.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
const session = vi.hoisted(() => ({ superuser: true }));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { username: 'me', is_superuser: session.superuser } }),
}));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const member = { user_id: 1, username: 'ann', name: 'Ann A', admin: true, added: true };
const team = {
  id: 4,
  name: 'Web team',
  description: '',
  groups: ['web-admins'],
  salt_groups: [] as string[],
  members: [
    { ...member, directory: false },
    { ...member, user_id: 2, username: 'bob', admin: false, added: false, directory: true },
  ],
  member: false,
  editable: true,
};
const wrapped = (element: React.ReactNode) =>
  render(<QueryClientProvider client={new QueryClient()}>{element}</QueryClientProvider>);

describe('teams', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    session.superuser = true;
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/users') ? [{ username: 'cat', name: '' }] : [team],
    }));
    mocks.post.mockResolvedValue({});
    mocks.put.mockResolvedValue({});
  });

  it('changes the LDAP groups and members', async () => {
    const user = userEvent.setup();
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Edit' }));
    await user.type(screen.getByLabelText('LDAP groups'), '{Enter}CN=Ops,DC=example{Enter}');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.put).toHaveBeenCalledWith('/api/v1/teams/4', {
        name: 'Web team',
        description: '',
        groups: ['web-admins', 'CN=Ops,DC=example'],
      })
    );

    await user.click(await screen.findByRole('button', { name: 'Members' }));
    expect(screen.getByRole('button', { name: 'Remove bob' })).toBeDisabled();
    await user.click(screen.getByRole('combobox', { name: 'Add someone' }));
    await user.click(await screen.findByRole('option', { name: 'cat' }));
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/teams/4/members', {
      username: 'cat',
      admin: false,
    });
  });

  it('adds teams for the groups in Salt', async () => {
    const user = userEvent.setup();
    mocks.post.mockImplementation(async (url: string, body: { name: string }) => {
      if (url === '/api/v1/netapi/') {
        return {
          data: {
            return: [
              {
                'ops%': ['.*'],
                'agartha/web%': [],
                megaman: ['test.ping'],
                'Web-Admins%': [],
                'db%': [],
              },
            ],
          },
        };
      }
      if (body.name === 'ops') throw new Error('There is already a team with this name.');
      return {};
    });
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Add from Salt' }));
    await user.click(await screen.findByRole('checkbox', { name: 'ops' }));
    expect(screen.getByText('All minions:').closest('li')).toHaveTextContent('All minions: .*');
    await user.click(screen.getByRole('checkbox', { name: 'db' }));
    expect(screen.getAllByRole('checkbox', { name: /./ }).length).toBe(2);
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/netapi/',
      [{ client: 'runner', fun: 'config.get', arg: ['external_auth:agartha'], kwarg: {} }],
      expect.anything()
    );
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(
      await screen.findByText('ops: There is already a team with this name.')
    ).toBeInTheDocument();
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/teams', {
      name: 'db',
      description: '',
      groups: ['db'],
    });
  });

  it('shows what the groups of a team may run', async () => {
    const user = userEvent.setup();
    mocks.get.mockResolvedValue({
      data: [{ ...team, groups: ['CN=Web-Admins,DC=example', 'old'] }],
    });
    mocks.post.mockResolvedValue({
      data: { return: [{ 'web-admins%': [{ 'web*': ['state.*', 'test.ping'] }] }] },
    });
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Salt permissions' }));
    expect((await screen.findByText('web*:')).closest('li')).toHaveTextContent(
      'web*: state.*, test.ping'
    );
    expect(screen.getByText('Not in Salt’s external_auth')).toBeInTheDocument();
  });

  it('gives a team permissions of Agartha’s own groups', async () => {
    const user = userEvent.setup();
    mocks.get.mockResolvedValue({ data: [{ ...team, salt_groups: ['agartha/old'] }] });
    mocks.post.mockResolvedValue({
      data: { return: [{ 'web-admins%': ['test.ping'], 'agartha/web%': ['service.restart'] }] },
    });
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Salt permissions' }));
    expect(await screen.findByText('Salt')).toBeInTheDocument();
    expect(screen.getAllByText('Agartha')).toHaveLength(2);
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    expect(screen.queryByRole('checkbox', { name: 'web-admins' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: 'agartha/web' }));
    await user.click(screen.getByRole('checkbox', { name: 'agartha/old' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(mocks.put).toHaveBeenCalledWith('/api/v1/teams/4/salt_groups', {
      salt_groups: ['agartha/web'],
    });
  });

  it('warns when members get permissions in Salt', async () => {
    const user = userEvent.setup();
    session.superuser = false;
    mocks.get.mockImplementation(async (url: string) => ({
      data: url.endsWith('/users') ? [] : [{ ...team, salt_groups: ['agartha/web'] }],
    }));
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Members' }));
    expect(screen.getByRole('alert')).toHaveTextContent('through agartha/web');
    expect(screen.queryByRole('button', { name: 'Salt permissions' })).not.toBeInTheDocument();
  });

  it('tells when Salt fails', async () => {
    const user = userEvent.setup();
    mocks.post.mockResolvedValue({
      data: { return: ['Exception occurred in runner config.get'] },
    });
    wrapped(<TeamsView />);
    await user.click(await screen.findByRole('button', { name: 'Add from Salt' }));
    expect(await screen.findByText(/didn’t return its external_auth/)).toBeInTheDocument();
  });

  it('finds teams by their members', async () => {
    const user = userEvent.setup();
    wrapped(<TeamsView />);
    await screen.findByText('Web team');
    await user.type(screen.getByLabelText('Search'), 'bob');
    expect(screen.getByText('Web team')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Search'), 'by');
    expect(screen.getByText('No teams match.')).toBeInTheDocument();
  });

  it('keeps others from changing teams', async () => {
    session.superuser = false;
    mocks.get.mockResolvedValue({ data: [{ ...team, editable: false }] });
    wrapped(<TeamsView />);
    await screen.findByText('Web team');
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('shares with a team', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    wrapped(<SharingFields value={{ shared: false, teams: [] }} onChange={onChange} />);
    await user.click(await screen.findByRole('combobox', { name: 'Share with a team' }));
    await user.click(screen.getByRole('option', { name: 'Web team' }));
    expect(onChange).toHaveBeenCalledWith({
      shared: false,
      teams: [{ team_id: 4, team: 'Web team', role: 'use' }],
    });
  });

  it('knows whether what a job needs is shared too', () => {
    const web = { team_id: 4, team: 'Web', role: 'use' as const };
    const private_ = { shared: false, teams: [] };
    expect(reachesAll(private_, { shared: false, teams: [] })).toBe(true);
    expect(reachesAll(private_, { shared: false, teams: [web] })).toBe(false);
    expect(reachesAll({ shared: false, teams: [web] }, { shared: false, teams: [web] })).toBe(true);
    expect(reachesAll({ shared: false, teams: [web] }, { shared: true, teams: [web] })).toBe(false);
    expect(reachesAll({ shared: true, teams: [] }, { shared: true, teams: [web] })).toBe(true);
  });
});
