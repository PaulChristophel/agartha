import { useState } from 'react';
import { Link } from 'react-router-dom';

import { Stack, Button } from '@mui/material';

import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import { masterRunOf } from 'src/utils/playbookOutput.ts';

import { runPath } from '../run/form.ts';
import StopJobDialog from './StopJobDialog.tsx';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';
import { playbookFromPath } from '../playbooks/runPlaybook.ts';
import { pendingMinions, commandFromLoad, unsuccessfulMinions } from './pastJob.ts';

/** Lets a past job be run again, retried where it didn't succeed, stopped, or saved. */
export default function JobActions({ job }: { job: JobDetails }) {
  const [saving, setSaving] = useState(false);
  // The minions to ask stay the same while the dialog is open, even if some answer meanwhile.
  const [stopping, setStopping] = useState<string[]>();
  const command = commandFromLoad(job.load);
  const playbook =
    command?.fun === 'ansible.playbooks'
      ? playbookFromPath(command.args[0])
      : masterRunOf(job.returns[0]?.return);
  if (!command && !playbook) return null;

  const pending = command ? pendingMinions(job) : [];
  const retry = command ? unsuccessfulMinions(job) : [];
  return (
    <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1 }}>
      {command && (
        <Button size="small" variant="outlined" component={Link} to={runPath(command)}>
          Run again…
        </Button>
      )}
      {command && retry.length > 0 && (
        <Button
          size="small"
          variant="outlined"
          component={Link}
          to={runPath({ ...command, tgt: retry.join(','), tgtType: 'list' })}
        >
          Retry {retry.length} unsuccessful…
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
        <Button size="small" variant="outlined" color="error" onClick={() => setStopping(pending)}>
          Stop…
        </Button>
      )}
      {stopping && (
        <StopJobDialog jid={job.jid} minions={stopping} onClose={() => setStopping(undefined)} />
      )}
      {command && saving && <SaveJobDialog command={command} onClose={() => setSaving(false)} />}
    </Stack>
  );
}
