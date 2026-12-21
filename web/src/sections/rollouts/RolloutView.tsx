import React, { useState } from 'react';
import { Link, useParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import {
  useRun,
  isActive,
  type Run,
  type RunStep,
  useStopRollout,
  useApproveStep,
} from 'src/hooks/runs/useRuns.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { formatMinutes } from './steps.ts';
import RunState from '../schedules/RunState.tsx';
import { formatCommandLine } from '../run/cli.ts';
import { describeTrigger } from '../schedules/timing.ts';

const describeStep = ({ command, playbook }: RunStep) =>
  playbook
    ? `Playbook ${playbook.playbook_id}, version ${playbook.version}, on ${playbook.place === 'runner' ? `the devices of inventory ${playbook.tgt}` : playbook.tgt}${playbook.place === 'master' ? ' from the Salt master' : ''}`
    : formatCommandLine(command);

const Step: React.FC<{ step: RunStep; index: number; rollout: Run; isNext: boolean }> = ({
  step,
  index,
  rollout,
  isNext,
}) => {
  const { run } = step;
  const upcoming = isActive(rollout);
  const approve = useApproveStep();
  const asks = isNext && Boolean(rollout.waiting_since);
  const approval = rollout.approvals?.find((item) => item.step === index);
  const before = rollout.steps?.[index - 1]?.run;
  // It starts once this time is over, when the server next looks.
  const due =
    isNext && !asks && step.wait > 0 && before?.finished_at
      ? new Date(new Date(before.finished_at).getTime() + step.wait * 60_000).toISOString()
      : null;
  return (
    <Paper component="li" variant="outlined" sx={{ p: 2, listStyle: 'none' }}>
      <Stack direction="row" useFlexGap spacing={1} sx={{ alignItems: 'center', flexWrap: 'wrap' }}>
        <Typography variant="subtitle1">
          {index + 1}. {step.name}
        </Typography>
        {run ? (
          <RunState state={run.state} />
        ) : (
          <Chip
            size="small"
            variant="outlined"
            color={asks ? 'warning' : 'default'}
            label={asks ? 'Needs approval' : upcoming ? 'Waiting' : 'Didn’t run'}
          />
        )}
        {run?.jid && <Link to={`/job/${run.jid}`}>Job {run.jid}</Link>}
      </Stack>
      <Box
        component="code"
        sx={{ display: 'block', fontFamily: 'monospace', fontSize: 14, overflowWrap: 'anywhere' }}
      >
        {describeStep(step)}
      </Box>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {run
          ? `Started ${formatTime(run.created_at)}${run.finished_at ? `, ended ${formatTime(run.finished_at)}` : ''}`
          : asks
            ? `Waiting since ${formatTime(rollout.waiting_since ?? undefined)}`
            : due
              ? `${step.approval ? 'Asks for approval' : 'Starts'} at ${formatTime(due)}`
              : [
                  step.wait > 0 && `${formatMinutes(step.wait)} after step ${index} succeeded`,
                  step.approval && !approval && 'needs an approval',
                ]
                  .filter(Boolean)
                  .join(', ')}
      </Typography>
      {approval && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          Approved by {approval.by}, {formatTime(approval.at)}
        </Typography>
      )}
      {asks && !rollout.manageable && (
        <Typography variant="body2" sx={{ mt: 1 }}>
          {rollout.started_by} can approve it, and so can teams that may edit the saved job.
        </Typography>
      )}
      {asks && rollout.manageable && (
        <Button
          variant="contained"
          sx={{ mt: 1 }}
          disabled={approve.isPending || approve.isSuccess}
          onClick={() => approve.mutate({ id: rollout.id, step: index })}
        >
          Approve step {index + 1}
        </Button>
      )}
      {approve.error && (
        <Alert severity="error" sx={{ mt: 1 }}>
          {errorMessage(approve.error)}
        </Alert>
      )}
      {run && (run.message || run.problems.length > 0) && (
        <Alert severity="error" sx={{ mt: 1, overflowWrap: 'anywhere' }}>
          {run.message}
          {run.problems.map(({ minion, message }) => (
            <div key={`${minion} ${message}`}>
              {minion}: {message}
            </div>
          ))}
        </Alert>
      )}
    </Paper>
  );
};

/** Shows how far a rollout is. */
const RolloutView: React.FC = () => {
  const { id = '' } = useParams();
  const { data: rollout, error } = useRun(id);
  const stop = useStopRollout();
  const [stopping, setStopping] = useState(false);

  if (!rollout) {
    return error ? (
      <Alert severity="error">{errorMessage(error)}</Alert>
    ) : (
      <CircularProgress color="success" />
    );
  }
  const steps = rollout.steps ?? [];
  const next = steps.findIndex(({ run }) => !run);
  return (
    <Stack spacing={2}>
      <Box>
        <Link to="/saved-jobs">All saved jobs</Link>
        <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
          <Typography variant="h4" sx={{ overflowWrap: 'anywhere' }}>
            {rollout.name}
          </Typography>
          {isActive(rollout) && rollout.manageable && (
            <Button color="error" onClick={() => setStopping(true)}>
              Stop
            </Button>
          )}
        </Stack>
        <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
          <RunState state={rollout.state} />
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            Started {formatTime(rollout.created_at)}
            {rollout.started_by && ` by ${rollout.started_by}`}
            {rollout.finished_at && `, ended ${formatTime(rollout.finished_at)}`}
            {rollout.trigger && `, after ${describeTrigger(rollout.trigger)}`}
          </Typography>
        </Stack>
      </Box>
      {rollout.message && <Alert severity="error">{rollout.message}</Alert>}
      {steps.length === 0 && <Alert severity="info">This run isn’t a rollout.</Alert>}
      <Stack component="ol" spacing={2} sx={{ p: 0, m: 0 }}>
        {steps.map((step, index) => (
          <Step
            key={`${index} ${step.name}`}
            step={step}
            index={index}
            rollout={rollout}
            isNext={index === next && isActive(rollout)}
          />
        ))}
      </Stack>
      {isActive(rollout) && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          {rollout.waiting_since
            ? 'The rollout goes on once the step is approved. Stop it if it shouldn’t.'
            : 'You can leave this page: the rollout goes on.'}
        </Typography>
      )}
      {stopping && (
        <ConfirmDialog
          title={`Stop ${rollout.name}?`}
          action="Stop"
          color="error"
          disabled={stop.isPending}
          onClose={() => {
            stop.reset();
            setStopping(false);
          }}
          onConfirm={() => stop.mutate(rollout.id, { onSuccess: () => setStopping(false) })}
        >
          <Typography>
            The remaining steps don’t start. A step that already runs goes on; you can stop it on
            the page of its job.
          </Typography>
          {stop.error && <Alert severity="error">{errorMessage(stop.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default RolloutView;
