import React from 'react';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import type { Run } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';

/** Shows a run from the moment it is requested. */
const RunOutcome: React.FC<{ isPending: boolean; error: unknown; run?: Run }> = ({
  isPending,
  error,
  run,
}) => (
  <>
    {isPending && (
      <>
        <LinearProgress aria-label="Starting the job" />
        <Typography variant="body2">
          The server prepares the job. If a playbook has requirements, installing them can take
          minutes. You can leave this page: the run goes on, and then shows among the jobs.
        </Typography>
      </>
    )}
    {Boolean(error) && <Alert severity="error">{errorMessage(error)}</Alert>}
    {run && (run.problems.length > 0 || run.message) && (
      <Alert severity="error">
        {run.message}
        {run.problems.length > 0 && (
          <div>
            {run.playbook
              ? 'The playbook doesn’t run on these minions:'
              : 'It didn’t work on these minions:'}
          </div>
        )}
        {run.problems.map(({ minion, message }) => (
          <div key={minion}>
            {minion}: {message}
          </div>
        ))}
      </Alert>
    )}
    {run?.state === 'succeeded' && !run.jid && (
      <Alert severity="success">
        {run.name} succeeded on {run.minions.length}{' '}
        {run.minions.length === 1 ? 'minion' : 'minions'}. Salt keeps no output of batches and
        salt-ssh. To see it, run the command on the Run page.
      </Alert>
    )}
    {run?.jid && (
      <JobDetailsPanel
        key={run.jid}
        jid={run.jid}
        submittedAt={new Date(run.created_at).getTime()}
        onMaster={run.on_master}
      />
    )}
  </>
);

export default RunOutcome;
