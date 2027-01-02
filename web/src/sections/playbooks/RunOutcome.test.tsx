import { it, vi, expect, describe } from 'vitest';
import { render, screen } from '@testing-library/react';

import type { Run } from 'src/hooks/runs/useRuns.ts';

import RunOutcome from './RunOutcome.tsx';

vi.mock('../jobs/JobDetailsPanel.tsx', () => ({ default: () => <div>Job details</div> }));

const run: Run = {
  id: 1,
  name: 'Update',
  schedule_id: null,
  state: 'running',
  jid: '2027',
  on_master: true,
  playbook: null,
  minions: [],
  problems: [],
  message: '',
  notification_error: '',
  created_at: '2027-01-01T12:00:00Z',
  finished_at: null,
};

describe('RunOutcome', () => {
  it('names minions that were restarted or are reached over SSH', () => {
    const message = 'The minion did not answer, and salt-ssh can’t restart it: Unit is masked.';
    render(
      <RunOutcome
        isPending={false}
        error={null}
        run={{
          ...run,
          recovered: [
            { minion: 'web1', how: 'restart', message: '' },
            { minion: 'web2', how: 'ssh', message },
          ],
        }}
      />
    );
    expect(screen.getByText('web1: Answers again after a restart.')).toBeInTheDocument();
    expect(
      screen.getByText(`web2: Ansible connects over SSH instead. ${message}`)
    ).toBeInTheDocument();
    expect(screen.getByText('Job details')).toBeInTheDocument();
  });

  it('says nothing if all minions answered', () => {
    render(<RunOutcome isPending={false} error={null} run={{ ...run, recovered: [] }} />);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
