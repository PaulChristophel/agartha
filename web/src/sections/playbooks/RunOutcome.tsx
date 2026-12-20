import React from 'react';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import type { Run } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';

/** Shows a playbook run from the moment it is requested. */
const RunOutcome: React.FC<{ isPending: boolean; error: unknown; run?: Run }> = ({
  isPending,
  error,
  run,
}) => (
  <>
    {isPending && (
      <>
        <LinearProgress aria-label="Starting the playbook" />
        <Typography variant="body2">
          The server prepares the playbook. If it has requirements, installing them can take
          minutes. You can leave this page: the run goes on, and then shows among the jobs.
        </Typography>
      </>
    )}
    {Boolean(error) && <Alert severity="error">{errorMessage(error)}</Alert>}
    {run && (run.problems.length > 0 || run.message) && (
      <Alert severity="error">
        {run.message}
        {run.problems.length > 0 && <div>The playbook doesn’t run on these minions:</div>}
        {run.problems.map(({ minion, message }) => (
          <div key={minion}>
            {minion}: {message}
          </div>
        ))}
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
