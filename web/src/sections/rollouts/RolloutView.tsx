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
import { recapSummary } from 'src/utils/hostRecaps.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HostRecaps from 'src/components/HostRecaps.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';
import RecoveredMinions from 'src/components/RecoveredMinions.tsx';

import { formatMinutes } from './steps.ts';
import RolloutGraph from './RolloutGraph.tsx';
import RunState from '../schedules/RunState.tsx';
import { formatCommandLine } from '../run/cli.ts';
import { describeTrigger } from '../schedules/timing.ts';
import { branches, describeConditions } from './graph.ts';

const describeStep = ({ command, playbook }: RunStep) =>
  playbook
    ? `Playbook ${playbook.playbook_id}, version ${playbook.version}, on ${playbook.place === 'runner' ? `the devices of inventory ${playbook.tgt}` : playbook.tgt}${playbook.place === 'master' ? ' from the Salt master' : ''}`
    : formatCommandLine(command);

const LABELS: Partial<Record<RunStep['state'], string>> = {
  approval: 'Needs approval',
  skipped: 'Didn’t run',
};

/** Tells a user who can’t approve a step who can. */
function whoApproves({ approval_by_other }: RunStep, rollout: Run): string {
  if (!approval_by_other) {
    return `${rollout.started_by} can approve it, and so can teams that may edit the saved job.`;
  }
  const others = 'Someone else who may edit the saved job, or another superuser, can approve it.';
  if (!rollout.manageable) {
    return `${rollout.started_by} started the rollout, and this step needs someone else’s approval. ${others}`;
  }
  // Only who started it can manage the rollout but not approve the step.
  return `You can’t approve this step, because ${
    rollout.schedule_id ? 'your schedule' : 'you'
  } started the rollout and the step needs someone else’s approval. ${others} You can still stop the rollout.`;
}

const Step: React.FC<{ step: RunStep; index: number; rollout: Run }> = ({
  step,
  index,
  rollout,
}) => {
  const { run, due } = step;
  const approve = useApproveStep();
  const asks = step.state === 'approval';
  const approval = rollout.approvals?.find((item) => item.step === index);
  const condition = describeConditions(step, index);
  // Usually, the order of the list tells enough.
  const explained = branches(rollout.steps ?? []) || step.wait > 0;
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
            label={LABELS[step.state] ?? 'Waiting'}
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
          ? `${run.state === 'queued' ? 'Queued since' : 'Started'} ${formatTime(run.created_at)}${run.finished_at ? `, ended ${formatTime(run.finished_at)}` : ''}`
          : asks
            ? `Waiting since ${formatTime(step.asked_at ?? undefined)}, fails without an approval at ${formatTime(
                new Date(
                  new Date(step.asked_at ?? 0).getTime() +
                    (step.approval_timeout || 10_080) * 60_000
                ).toISOString()
              )}`
            : due && step.wait > 0
              ? `${step.approval ? 'Asks for approval' : 'Starts'} at ${formatTime(due)}`
              : [
                  explained &&
                    `${step.state === 'skipped' ? 'Only' : 'Starts'} ${step.wait > 0 ? `${formatMinutes(step.wait)} ` : ''}${condition}`,
                  step.approval &&
                    !approval &&
                    `needs an approval${step.approval_by_other ? ' from someone other than whoever started the rollout' : ''}`,
                ]
                  .filter(Boolean)
                  .join(', ')}
      </Typography>
      {approval && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          Approved by {approval.by}, {formatTime(approval.at)}
        </Typography>
      )}
      {run?.received && Object.keys(run.received).length > 0 && (
        <Typography variant="body2" sx={{ color: 'text.secondary', overflowWrap: 'anywhere' }}>
          From earlier steps:{' '}
          {Object.entries(run.received)
            .map(
              ([name, value]) =>
                `${name} = ${typeof value === 'string' ? value : JSON.stringify(value)}`
            )
            .join(', ')}
        </Typography>
      )}
      {asks && !step.approvable && (
        <Typography variant="body2" sx={{ mt: 1 }}>
          {whoApproves(step, rollout)}
        </Typography>
      )}
      {asks && step.approvable && (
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
        <Alert
          severity={['queued', 'starting'].includes(run.state) ? 'info' : 'error'}
          sx={{ mt: 1, overflowWrap: 'anywhere' }}
        >
          {run.message}
          {run.problems.map(({ minion, message }) => (
            <div key={`${minion} ${message}`}>
              {minion}: {message}
            </div>
          ))}
        </Alert>
      )}
      <RecoveredMinions minions={run?.recovered} />
      {run?.hosts && run.hosts.length > 0 && (
        <details>
          <summary>
            <Typography variant="body2" component="span">
              {recapSummary(run.hosts)}
            </Typography>
          </summary>
          <HostRecaps hosts={run.hosts} />
        </details>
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
      {rollout.message && (
        <Alert severity={['succeeded', 'queued'].includes(rollout.state) ? 'info' : 'error'}>
          {rollout.message}
        </Alert>
      )}
      {steps.length === 0 && <Alert severity="info">This run isn’t a rollout.</Alert>}
      <RolloutGraph steps={steps} />
      <Stack component="ol" spacing={2} sx={{ p: 0, m: 0 }}>
        {steps.map((step, index) => (
          <Step key={`${index} ${step.name}`} step={step} index={index} rollout={rollout} />
        ))}
      </Stack>
      {isActive(rollout) && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          {rollout.waiting_since
            ? 'The step starts once it is approved. Stop the rollout if it shouldn’t.'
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
            The remaining steps don’t start. Steps that already run go on; you can stop them on the
            pages of their jobs.
          </Typography>
          {stop.error && <Alert severity="error">{errorMessage(stop.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default RolloutView;
