import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import SchedulesView from './SchedulesView.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }));
vi.mock('src/api/session.ts', () => ({ useSession: () => ({ authUser: { username: 'me' } }) }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const schedule = {
  id: 3,
  job_id: 5,
  job_name: 'Update',
  owner: 'me',
  own: true,
  cron: '0 3 * * *',
  run_at: null,
  time_zone: 'UTC',
  enabled: true,
  next_run: '2030-01-01T03:00:00Z',
  time_limit: 60,
  notify: 'failure',
  channels: ['Ops'],
  last_run: null,
};
const answers: Record<string, unknown> = {
  '/api/v1/saved_jobs': [
    { id: 5, name: 'Update', owner: 'me' },
    { id: 6, name: 'Foreign', owner: 'someone' },
  ],
  '/api/v1/notifications/channels': [{ name: 'Ops', type: 'teams' }],
  '/api/v1/credentials/status': { enabled: true },
  '/api/v1/credentials': [
    { id: 7, name: 'Statuses', kind: 'git_token' },
    { id: 8, name: 'Key', kind: 'ssh_key' },
  ],
  '/api/v1/runs': [
    {
      id: 9,
      state: 'missed',
      jid: '',
      message: 'Agartha wasn’t running at the time.',
      problems: [{ minion: 'web1', message: 'Down.' }],
      notification_error: 'Ops: status 404',
      report_error: 'The token has expired.',
      created_at: '2026-01-01T03:00:00Z',
    },
  ],
};

const show = async (schedules: object[], address = '/schedules') => {
  mocks.get.mockImplementation((url: string) =>
    Promise.resolve({ data: url === '/api/v1/schedules' ? schedules : answers[url] })
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[address]}>
        <SchedulesView />
      </MemoryRouter>
    </QueryClientProvider>
  );
  await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());
};

describe('SchedulesView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    [mocks.post, mocks.put, mocks.delete].forEach((mock) => mock.mockResolvedValue({ data: {} }));
  });

  it('schedules only own jobs', async () => {
    const user = userEvent.setup();
    await show([]);
    await user.click(screen.getByRole('button', { name: 'New schedule' }));
    const dialog = within(screen.getByRole('dialog'));
    expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.click(dialog.getByLabelText(/Saved job/));
    expect(screen.queryByRole('option', { name: 'Foreign' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: 'Update' }));
    await user.click(dialog.getByRole('button', { name: 'Save' }));
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/schedules',
      expect.objectContaining({ job_id: 5, cron: '0 3 * * *', run_at: null, notify: 'never' })
    );
  });

  it('keeps everything when a schedule is edited', async () => {
    const user = userEvent.setup();
    await show([{ ...schedule, enabled: false }]);
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(screen.getByRole('button', { name: 'Send a test to Ops (teams)' }));
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/notifications/test', { channel: 'Ops' });
    await user.click(screen.getByRole('button', { name: 'Save' }));
    const { job_id, cron, run_at, time_zone, time_limit, notify, channels } = schedule;
    expect(mocks.put).toHaveBeenCalledWith('/api/v1/schedules/3', {
      ...{ job_id, cron, run_at, time_zone, time_limit, notify, channels },
      enabled: false,
      webhook: null,
      report: null,
      new_secret: false,
      answers: {},
    });
  });

  it('lets superusers only pause and delete what belongs to others', async () => {
    const user = userEvent.setup();
    await show([{ ...schedule, own: false, owner: 'someone' }]);
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Run now' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Pause' }));
    expect(mocks.put).toHaveBeenCalledWith('/api/v1/schedules/3/enabled', { enabled: false });
  });

  it('opens the history from a link in a notification', async () => {
    await show([schedule], '/schedules?schedule=3');
    expect(await screen.findByText(/wasn’t running at the time/)).toBeInTheDocument();
    expect(screen.getByText(/web1: Down\./)).toBeInTheDocument();
    expect(screen.getByText(/Not everyone was notified\. Ops: status 404/)).toBeInTheDocument();
    expect(screen.getByText(/doesn’t show the result\. The token has/)).toBeInTheDocument();
  });

  it('loads older runs after the last one that is shown', async () => {
    const user = userEvent.setup();
    const [run] = answers['/api/v1/runs'] as object[];
    const runs = (from: number, count: number) =>
      Array.from({ length: count }, (_, i) => ({
        ...run,
        id: from - i,
        message: `Run ${from - i}.`,
      }));
    await show([schedule]);
    mocks.get.mockImplementation(
      async (_url: string, { params }: { params: { before?: number } }) => ({
        data: params.before ? runs(params.before - 1, 2) : runs(100, 50),
      })
    );
    await user.click(screen.getByRole('button', { name: 'History' }));
    await user.click(await screen.findByRole('button', { name: 'Load older runs' }));
    expect(await screen.findByText('Run 49.')).toBeInTheDocument();
    expect(screen.getByText('Run 100.')).toBeInTheDocument();
    expect(mocks.get).toHaveBeenLastCalledWith(
      '/api/v1/runs',
      expect.objectContaining({ params: { schedule_id: 3, before: 51 } })
    );
    expect(screen.queryByRole('button', { name: 'Load older runs' })).not.toBeInTheDocument();
  });

  it('finds schedules by job and owner', async () => {
    const user = userEvent.setup();
    await show([schedule, { ...schedule, id: 4, job_name: 'Backup', owner: 'someone' }]);
    await user.type(screen.getByLabelText('Search'), 'SOME');
    expect(screen.getByText('Backup')).toBeInTheDocument();
    expect(screen.queryByText('Update')).not.toBeInTheDocument();
    await user.type(screen.getByLabelText('Search'), 'x');
    expect(screen.getByText('No schedules match.')).toBeInTheDocument();
  });

  it('shows the address and secret of a new webhook', async () => {
    const user = userEvent.setup();
    const webhook = { event: 'push', pattern: 'main', path: '/hooks/abc' };
    mocks.post.mockResolvedValue({
      data: { ...schedule, webhook: { ...webhook, secret: 'the-secret' } },
    });
    await show([{ ...schedule, id: 4, cron: '', next_run: null, webhook }]);
    expect(screen.getByText('After a push to main')).toBeVisible();
    expect(screen.queryByText('Paused')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'New schedule' }));
    await user.click(await screen.findByRole('combobox', { name: /Saved job/ }));
    await user.click(await screen.findByRole('option', { name: 'Update' }));
    await user.click(screen.getByRole('combobox', { name: 'Repeat' }));
    await user.click(screen.getByRole('option', { name: 'After a push or tag in Git' }));
    await user.type(screen.getByRole('textbox', { name: /Branches/ }), 'main');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByDisplayValue('the-secret')).toBeVisible();
    expect(screen.getByDisplayValue(`${window.location.origin}/hooks/abc`)).toBeVisible();
    expect(mocks.post).toHaveBeenCalledWith(
      '/api/v1/schedules',
      expect.objectContaining({
        cron: '',
        run_at: null,
        enabled: true,
        webhook: { event: 'push', pattern: 'main' },
      })
    );
    await user.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('reports the results of a webhook to Git', async () => {
    const user = userEvent.setup();
    const webhook = { event: 'push', pattern: '', path: '/hooks/abc' };
    await show([{ ...schedule, cron: '', next_run: null, webhook }]);
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(screen.getByRole('switch', { name: 'Report the result to Git' }));
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.type(
      await screen.findByRole('textbox', { name: /Repository/ }),
      'https://gitlab.example.com/team/plays'
    );
    expect(screen.getByRole('combobox', { name: 'Git server' })).toHaveTextContent('GitLab');
    await user.click(screen.getByRole('combobox', { name: /Access token/ }));
    expect(screen.queryByRole('option', { name: 'Key' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: 'Statuses' }));
    const report = {
      server: 'gitlab',
      url: 'https://gitlab.example.com/team/plays',
      credential_id: 7,
      label: '',
    };
    await user.click(screen.getByRole('button', { name: 'Check access' }));
    expect(await screen.findByText(/can read the repository/)).toBeInTheDocument();
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/schedules/report/check', report);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(mocks.put).toHaveBeenCalledWith(
      '/api/v1/schedules/3',
      expect.objectContaining({ webhook: { event: 'push', pattern: '' }, report })
    );
  });
});
