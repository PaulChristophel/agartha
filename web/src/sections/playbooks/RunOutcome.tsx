import React from 'react';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import { useRun, type Run } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import RecoveredMinions from 'src/components/RecoveredMinions.tsx';

import CancelRun from '../schedules/CancelRun.tsx';
import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';

const Preparing: React.FC = () => (
  <>
    <LinearProgress aria-label="Starting the job" />
    <Typography variant="body2">
      The server prepares the job. If a playbook has requirements, installing them can take minutes.
      You can leave this page: the run goes on, and then shows among the jobs.
    </Typography>
  </>
);

const Result: React.FC<{ run: Run }> = ({ run }) => (
  <>
    {(run.problems.length > 0 || run.message) && (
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
    <RecoveredMinions minions={run.recovered} />
    {run.state === 'succeeded' && !run.jid && (
      <Alert severity="success">
        {run.name} succeeded on {run.minions.length}{' '}
        {run.minions.length === 1 ? 'minion' : 'minions'}. Salt keeps no output of batches. To see
        it, run the command on the Run page.
      </Alert>
    )}
    {run.jid && (
      <JobDetailsPanel
        key={run.jid}
        jid={run.jid}
        submittedAt={new Date(run.created_at).getTime()}
        onMaster={run.on_master}
      />
    )}
  </>
);

/** Follows a run that has to wait for others, or whose job the server looks for. */
const Waiting: React.FC<{ first: Run }> = ({ first }) => {
  const { data: run = first } = useRun(String(first.id));
  if (run.state === 'queued') {
    return (
      <Alert severity="info" action={<CancelRun run={run} />}>
        {run.name} is queued. {run.message} You can leave this page: it starts on its own, and the
        Saved jobs page lists it until then.
      </Alert>
    );
  }
  const preparing = run.state === 'starting' || (run.state === 'running' && !run.jid);
  if (preparing && run.message) return <Alert severity="info">{run.message}</Alert>;
  return preparing ? <Preparing /> : <Result run={run} />;
};

/** Shows a run from the moment it is requested. */
const RunOutcome: React.FC<{ isPending: boolean; error: unknown; run?: Run }> = ({
  isPending,
  error,
  run,
}) => (
  <>
    {isPending && <Preparing />}
    {Boolean(error) && <Alert severity="error">{errorMessage(error)}</Alert>}
    {run &&
      (run.state === 'queued' || run.state === 'starting' ? (
        <Waiting key={run.id} first={run} />
      ) : (
        <Result run={run} />
      ))}
  </>
);

export default RunOutcome;
