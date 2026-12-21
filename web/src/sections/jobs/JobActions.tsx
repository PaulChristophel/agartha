import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useQuery, useMutation } from '@tanstack/react-query';

import { Alert, Stack, Button } from '@mui/material';

import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';
import { findRun, type Run, startRun } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';
import { masterRunOf, runnerRunOf, unsuccessfulHosts } from 'src/utils/playbookOutput.ts';

import { runPath } from '../run/form.ts';
import { start } from '../playbooks/salt.ts';
import StopJobDialog from './StopJobDialog.tsx';
import type { RunCommand } from '../run/command.ts';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';
import { playbookFromPath } from '../playbooks/minions.ts';
import { pendingMinions, commandFromLoad, unsuccessfulMinions } from './pastJob.ts';

const plural = (count: number, word: string) => `${count} ${word}${count === 1 ? '' : 's'}`;

/** Starts a job again on some of its targets, as the run that started it if there is one. */
async function startRetry(
  targets: string[],
  command: RunCommand | null,
  run: Run | null | undefined
) {
  const tgt = targets.join(',');
  const submittedAt = Date.now();
  if (run?.playbook) {
    const started = await startRun({
      name: run.name,
      playbook:
        run.playbook.place === 'runner'
          ? { ...run.playbook, limit: tgt }
          : { ...run.playbook, tgt, tgtType: 'list' },
    });
    if (!started.jid) throw new Error(started.message || 'The playbook did not start.');
    return { jid: started.jid, onMaster: started.on_master, submittedAt };
  }
  if (!command) throw new Error('Agartha doesn’t know how this job was started.');
  const started = await start({ ...command, tgt, tgtType: 'list' });
  if (!started.jid) throw new Error('None of the minions answered, so nothing started.');
  return { jid: started.jid, onMaster: false, submittedAt };
}

/** Lets a past job be run again, retried where it didn't succeed, stopped, or saved. */
export default function JobActions({ job }: { job: JobDetails }) {
  const navigate = useNavigate();
  const [saving, setSaving] = useState(false);
  // The minions to ask stay the same while the dialog is open, even if some answer meanwhile.
  const [stopping, setStopping] = useState<string[]>();
  // Only Agartha can run a playbook on devices again, because Salt doesn’t keep its credentials.
  const runnerRun = runnerRunOf(job.load);
  const command = runnerRun ? null : commandFromLoad(job.load);
  const masterRun = masterRunOf(job.returns[0]?.return);
  const playbook =
    command?.fun === 'ansible.playbooks'
      ? playbookFromPath(command.args[0])
      : (runnerRun?.playbook ?? masterRun);
  // Playbooks that Agartha started run again in the same way, which copies their files first.
  const { data: run } = useQuery({
    queryKey: ['runs', 'jid', job.jid],
    queryFn: () => findRun(job.jid),
    enabled: Boolean(playbook),
    staleTime: Infinity,
  });
  const retry = useMutation({
    mutationFn: (targets: string[]) => startRetry(targets, command, run),
    onSuccess: ({ jid, ...state }) => navigate(`/job/${encodeURIComponent(jid)}`, { state }),
  });
  if (!command && !playbook) return null;

  const pending = command ? pendingMinions(job) : [];
  // A playbook on the master reaches the minions through Ansible, whose recap names the failures.
  let unsuccessful: string[] = [];
  if (masterRun) unsuccessful = run?.playbook ? unsuccessfulHosts(masterRun) : [];
  else if (runnerRun && run?.playbook) {
    unsuccessful = unsuccessfulHosts({ result: job.returns[0]?.return });
  } else if (command) unsuccessful = unsuccessfulMinions(job);
  return (
    <Stack spacing={1}>
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1 }}>
        {unsuccessful.length > 0 && (
          <Button
            size="small"
            variant="contained"
            color="warning"
            disabled={retry.isPending}
            onClick={() => retry.mutate(unsuccessful)}
          >
            {retry.isPending
              ? 'Starting…'
              : `Retry on ${plural(unsuccessful.length, masterRun || runnerRun ? 'failed host' : 'unsuccessful minion')}`}
          </Button>
        )}
        {command && (
          <Button size="small" variant="outlined" component={Link} to={runPath(command)}>
            Run again…
          </Button>
        )}
        {playbook && (
          <Button
            size="small"
            variant="outlined"
            component={Link}
            to={`/playbook/${playbook.id}?version=${playbook.version}`}
          >
            Playbook version {playbook.version}
          </Button>
        )}
        {command && (
          <Button size="small" variant="outlined" onClick={() => setSaving(true)}>
            Save job
          </Button>
        )}
        {pending.length > 0 && (
          <Button
            size="small"
            variant="outlined"
            color="error"
            onClick={() => setStopping(pending)}
          >
            Stop…
          </Button>
        )}
      </Stack>
      {retry.error && <Alert severity="error">{errorMessage(retry.error)}</Alert>}
      {stopping && (
        <StopJobDialog jid={job.jid} minions={stopping} onClose={() => setStopping(undefined)} />
      )}
      {command && saving && <SaveJobDialog command={command} onClose={() => setSaving(false)} />}
    </Stack>
  );
}
