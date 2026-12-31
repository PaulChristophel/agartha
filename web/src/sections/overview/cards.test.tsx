import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import type { Run } from 'src/hooks/runs/useRuns.ts';

import SyncCard from './SyncCard.tsx';
import TokensCard from './TokensCard.tsx';
import WaitingCard from './WaitingCard.tsx';
import DevicesCard from './DevicesCard.tsx';
import ActivityCard from './ActivityCard.tsx';
import FailuresCard from './FailuresCard.tsx';
import ProblemsCard from './ProblemsCard.tsx';
import UpcomingCard from './UpcomingCard.tsx';
import { runPage, waitingSteps } from './cards.ts';
import QuietMinionsCard from './QuietMinionsCard.tsx';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  keys: { minions: ['web1', 'web2'], isLoading: false, error: null as Error | null },
  failedReturns: 0,
  returnsError: null as Error | null,
  superuser: true,
}));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { is_superuser: mocks.superuser } }),
}));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));
vi.mock('src/hooks/netapi/wheel/useKeys.ts', () => ({ default: () => mocks.keys }));
vi.mock('src/hooks/saltReturn/useReturnPaginated.ts', () => ({
  default: () => ({
    isLoading: false,
    totalCount: mocks.failedReturns,
    returns: [],
    error: mocks.returnsError,
  }),
}));

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const later = (minutes: number) => new Date(Date.now() + minutes * 60_000).toISOString();

const run = (change: Partial<Run>): Run => ({
  id: 1,
  name: 'Deploy',
  schedule_id: null,
  state: 'running',
  jid: '',
  on_master: false,
  playbook: null,
  minions: [],
  problems: [],
  message: '',
  notification_error: '',
  created_at: ago(5),
  finished_at: null,
  ...change,
});

const show = (card: React.ReactNode) =>
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <MemoryRouter>{card}</MemoryRouter>
    </QueryClientProvider>
  );

beforeEach(() => {
  vi.clearAllMocks();
  mocks.keys = { minions: ['web1', 'web2'], isLoading: false, error: null };
  mocks.failedReturns = 0;
  mocks.returnsError = null;
  mocks.superuser = true;
});

describe('helpers', () => {
  it('finds the steps that wait and when they fail', () => {
    const asked = '2026-12-22T10:00:00Z';
    const waiting = run({
      steps: [
        {
          name: 'Canary',
          state: 'succeeded',
          command: {} as never,
          playbook: null,
          wait: 0,
          time_limit: 60,
          run: null,
        },
        {
          name: 'All',
          state: 'approval',
          approvable: true,
          asked_at: asked,
          approval_timeout: 30,
          command: {} as never,
          playbook: null,
          wait: 0,
          time_limit: 60,
          run: null,
        },
        {
          name: 'Later',
          state: 'approval',
          approvable: true,
          asked_at: asked,
          command: {} as never,
          playbook: null,
          wait: 0,
          time_limit: 60,
          run: null,
        },
      ],
    });
    expect(waitingSteps(waiting)).toEqual([
      { step: 2, name: 'All', failsAt: new Date('2026-12-22T10:30:00Z') },
      // Without a time limit, a step waits 7 days.
      { step: 3, name: 'Later', failsAt: new Date('2026-12-29T10:00:00Z') },
    ]);
    const others = waiting.steps!.map((step) => ({ ...step, approvable: false }));
    expect(waitingSteps({ ...waiting, steps: others })).toEqual([]);
  });

  it('links runs to their pages', () => {
    expect(runPage(run({ steps: [] }))).toBe('/rollout/1');
    expect(runPage(run({ jid: '2026' }))).toBe('/job/2026');
    expect(runPage(run({}))).toBeUndefined();
  });
});

describe('cards', () => {
  it('shows what waits for an approval', async () => {
    mocks.get.mockResolvedValue({
      data: [
        run({
          started_by: 'alice',
          steps: [
            {
              name: 'All',
              state: 'approval',
              approvable: true,
              asked_at: ago(1),
              approval_timeout: 30,
              command: {} as never,
              playbook: null,
              wait: 0,
              time_limit: 60,
              run: null,
            },
          ],
        }),
      ],
    });
    show(<WaitingCard />);
    expect(await screen.findByRole('link', { name: 'Deploy: step 1, All' })).toHaveAttribute(
      'href',
      '/rollout/1'
    );
    expect(
      screen.getByText(/Started by alice\. Fails in 29 minutes without an approval\./)
    ).toBeInTheDocument();
  });

  it('says when nothing waits', async () => {
    mocks.get.mockResolvedValue({ data: [run({ steps: [] })] });
    show(<WaitingCard />);
    expect(await screen.findByText('No rollout waits for your approval.')).toBeInTheDocument();
  });

  it('does not claim that nothing failed when it could not check', async () => {
    mocks.returnsError = new Error('Database error');
    mocks.get.mockResolvedValue({ data: [] });
    show(<FailuresCard />);
    expect(
      await screen.findByText(/Couldn’t check for failed Salt returns: Database error/)
    ).toBeInTheDocument();
    expect(screen.queryByText(/Nothing failed/)).not.toBeInTheDocument();
  });

  it('lists the failures of the last day', async () => {
    mocks.failedReturns = 3;
    mocks.get.mockResolvedValue({
      data: [
        run({
          id: 2,
          name: 'Patch',
          state: 'failed',
          jid: '2026',
          message: 'Timed out',
          created_at: ago(60),
        }),
        run({ id: 3, name: 'Old', state: 'failed', created_at: ago(2 * 24 * 60) }),
        run({ id: 4, name: 'Fine', state: 'succeeded' }),
      ],
    });
    show(<FailuresCard />);
    expect(await screen.findByRole('link', { name: 'Patch' })).toHaveAttribute('href', '/job/2026');
    expect(screen.getByText(/Timed out/)).toBeInTheDocument();
    expect(screen.queryByText('Old')).not.toBeInTheDocument();
    expect(screen.queryByText('Fine')).not.toBeInTheDocument();
    const returns = screen.getByRole('link', {
      name: '3 failed Salt returns in the last 24 hours',
    });
    expect(returns.getAttribute('href')).toMatch(
      /^\/returns\/\?success=false&since=\d{4}-\d\d-\d\dT\d\d%3A\d\d$/
    );
  });

  it('lists the next scheduled runs in order', async () => {
    mocks.get.mockResolvedValue({
      data: [
        { id: 1, job_name: 'Nightly', enabled: true, next_run: later(600), own: true, owner: 'me' },
        { id: 2, job_name: 'Soon', enabled: true, next_run: later(30), own: false, owner: 'bob' },
        { id: 3, job_name: 'Off', enabled: false, next_run: later(10), own: true, owner: 'me' },
      ],
    });
    show(<UpcomingCard />);
    await screen.findByText('Soon');
    expect(
      screen.getAllByRole('link', { name: /Nightly|Soon/ }).map((link) => link.textContent)
    ).toEqual(['Soon', 'Nightly']);
    expect(screen.getByText(/in 30 minutes · bob/)).toBeInTheDocument();
    expect(screen.queryByText('Off')).not.toBeInTheDocument();
  });

  it('sends the accepted keys and lists the quiet minions', async () => {
    mocks.post.mockResolvedValue({
      data: { days: 3, accepted: 2, count: 1, minions: [{ id: 'web2', last_return: null }] },
    });
    show(<QuietMinionsCard />);
    expect(await screen.findByRole('link', { name: 'web2' })).toHaveAttribute(
      'href',
      '/minion/web2'
    );
    expect(screen.getByText('No stored returns')).toBeInTheDocument();
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/dashboard/quiet_minions',
      { minions: ['web1', 'web2'], days: 3 },
      expect.anything()
    );
  });

  it('shows why the keys are missing', async () => {
    mocks.keys = { minions: [], isLoading: false, error: new Error('Salt refused this') };
    show(<QuietMinionsCard />);
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Salt refused this'));
    expect(mocks.post).not.toHaveBeenCalled();
  });

  it('lists the devices in trouble by their lists', async () => {
    mocks.get.mockResolvedValue({
      data: [
        {
          id: 3,
          name: 'Lobby',
          count: 5,
          devices: [
            {
              host: 'pi1',
              unreachable: true,
              failures: 0,
              run_id: 1,
              run_name: 'Update',
              updated_at: ago(5),
            },
            {
              host: 'pi2',
              unreachable: false,
              failures: 1,
              run_id: 1,
              run_name: 'Update',
              updated_at: ago(5),
            },
          ],
        },
      ],
    });
    show(<DevicesCard />);
    expect(await screen.findByRole('link', { name: 'Lobby: 5 devices' })).toHaveAttribute(
      'href',
      '/devices/3'
    );
    expect(screen.getByText(/pi1: unreachable in Update/)).toBeInTheDocument();
    expect(screen.getByText(/pi2: 1 failed task in Update/)).toBeInTheDocument();
    expect(screen.getByText('and 2 more')).toBeInTheDocument();
  });

  it('lists the sources that failed', async () => {
    mocks.get.mockResolvedValue({
      data: [
        { kind: 'playbook', id: 2, name: 'site', error: 'auth failed', checked_at: ago(20) },
        { kind: 'inventory', id: 4, name: 'lab', error: 'no such ref', checked_at: ago(30) },
      ],
    });
    show(<SyncCard />);
    expect(await screen.findByRole('link', { name: 'Playbook site' })).toHaveAttribute(
      'href',
      '/playbook/2'
    );
    expect(screen.getByRole('link', { name: 'Device list lab' })).toHaveAttribute(
      'href',
      '/devices/4'
    );
    expect(screen.getByText(/auth failed/)).toBeInTheDocument();
  });

  it('lists the tokens that expire within a week', async () => {
    const days = (n: number) => later(n * 24 * 60);
    mocks.get.mockResolvedValue({
      data: [
        { id: 1, name: 'ci', expires_at: days(3), last_used_at: null },
        { id: 2, name: 'later', expires_at: days(30), last_used_at: null },
        { id: 3, name: 'gone', expires_at: ago(60), last_used_at: null },
        { id: 4, name: 'forever', expires_at: null, last_used_at: null },
        { id: 5, name: 'deploy', expires_at: days(1), last_used_at: ago(10) },
      ],
    });
    show(<TokensCard />);
    await screen.findByText('API token ci');
    expect(
      screen.getAllByRole('link', { name: /API token/ }).map((link) => link.textContent)
    ).toEqual(['API token deploy', 'API token ci']);
    expect(screen.getByText(/Expires in 3 days, never used/)).toBeInTheDocument();
  });

  it('shows the latest activity to superusers', async () => {
    mocks.get.mockResolvedValue({
      data: {
        count: 2,
        results: [
          {
            id: 2,
            time: ago(1),
            username: 'alice',
            known: true,
            action: 'token.create',
            summary: 'ci',
            status: 201,
            details: {},
          },
          {
            id: 1,
            time: ago(2),
            username: 'mallory',
            known: false,
            action: 'auth.login',
            summary: '',
            status: 401,
            details: { reason: 'wrong password' },
          },
        ],
      },
    });
    show(<ActivityCard />);
    expect(await screen.findByText(/alice · /)).toBeInTheDocument();
    expect(screen.getByText(/: wrong password$/)).toBeInTheDocument();
    expect(screen.getByText(/mallory \(unknown\) · .* · failed \(401\)/)).toBeInTheDocument();
  });

  it('shows no activity to others', () => {
    mocks.superuser = false;
    const { container } = show(<ActivityCard />);
    expect(container).toBeEmptyDOMElement();
    expect(mocks.get).not.toHaveBeenCalled();
  });
});

it('sums up what is wrong, without what the user may not see', async () => {
  mocks.get.mockResolvedValue({
    data: {
      counts: { conformity: 5, quiet: 1, failures: 0 },
      quiet_days: 3,
      alerts: [
        { kind: 'quiet', subject: 'db1', since: null },
        ...['a', 'b', 'c', 'd', 'e'].map((subject) => ({
          kind: 'conformity',
          subject,
          since: null,
        })),
      ],
    },
  });
  show(<ProblemsCard />);
  expect(await screen.findByText('5 minions don’t conform with the highstate')).toHaveAttribute(
    'href',
    '/conformity'
  );
  expect(screen.getByText('a, b, c, …')).toBeInTheDocument();
  expect(screen.getByText('1 minion returned nothing for 3 days')).toBeInTheDocument();
  expect(screen.queryByText(/function/)).toBeNull();
  expect(screen.queryByText(/key/)).toBeNull();
});
