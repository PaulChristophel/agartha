import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { usePlaybooks } from 'src/hooks/playbooks/usePlaybooks.ts';
import { useSchedules } from 'src/hooks/schedules/useSchedules.ts';
import {
  startRun,
  useQueuedRuns,
  useWaitingRuns,
  useSavedJobRuns,
} from 'src/hooks/runs/useRuns.ts';
import {
  type Inventory,
  useInventories,
  withInventoryName,
} from 'src/hooks/inventories/useInventories.ts';
import {
  useSavedJobs,
  type SavedJob,
  startsOnServer,
  useDeleteSavedJob,
} from 'src/hooks/savedJobs/useSavedJobs.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { runPath } from '../run/form.ts';
import RunJobDialog from './RunJobDialog.tsx';
import OutputView from '../run/OutputView.tsx';
import { branches } from '../rollouts/graph.ts';
import SaveJobDialog from './SaveJobDialog.tsx';
import { useRunner } from '../run/useRunner.ts';
import { formatCommandLine } from '../run/cli.ts';
import type { Answers } from '../survey/survey.ts';
import CancelRun from '../schedules/CancelRun.tsx';
import SharingChips from '../teams/SharingChips.tsx';
import RunOutcome from '../playbooks/RunOutcome.tsx';
import FreezeNotice from '../freezes/FreezeNotice.tsx';
import RolloutDialog from '../rollouts/RolloutDialog.tsx';
import HistoryDialog from '../schedules/HistoryDialog.tsx';
import ScheduleDialog from '../schedules/ScheduleDialog.tsx';
import TransferButtons from '../transfer/TransferButtons.tsx';

const code = { fontFamily: 'monospace', fontSize: 14, overflowWrap: 'anywhere' } as const;

/** Describes a job in one line: a command, a playbook with where it runs, or the steps of a rollout. */
function describeJob(
  { command, playbook, steps }: SavedJob,
  names: Map<number, string>,
  jobs: SavedJob[],
  inventories: Inventory[]
): string {
  if (steps?.length) {
    return steps
      .map(({ job_id, ...target }) => {
        const { tgt } = withInventoryName(target, inventories);
        const name = jobs.find(({ id }) => id === job_id)?.name ?? `Job ${job_id}`;
        return tgt ? `${name} on ${tgt}` : name;
      })
      .join(branches(steps) ? ', ' : ' → ');
  }
  if (!playbook) return formatCommandLine(withInventoryName(command, inventories));
  return [
    `${names.get(playbook.playbook_id) ?? `Playbook ${playbook.playbook_id}`},`,
    playbook.version ? `version ${playbook.version},` : 'latest version,',
    `on ${playbook.tgtType === 'glob' ? '' : `${playbook.tgtType} `}${withInventoryName(playbook, inventories).tgt}`,
    ...(playbook.limit ? [`limited to ${playbook.limit}`] : []),
    ...(playbook.place === 'master' ? ['from the Salt master'] : []),
    ...(playbook.place === 'runner' ? ['from its runner'] : []),
    ...(playbook.check ? ['(check only)'] : []),
  ].join(' ');
}

const isRollout = ({ steps }: SavedJob) => Boolean(steps?.length);

const JobHistory: React.FC<{ job: SavedJob; onClose: () => void }> = ({ job, onClose }) => {
  const history = useSavedJobRuns(job.id);
  return (
    <HistoryDialog
      name={job.name}
      history={history}
      onClose={onClose}
      note={
        startsOnServer(job)
          ? undefined
          : 'These are the runs by schedules, webhooks and API tokens. Those that people start are on the Jobs page.'
      }
    />
  );
};

const SavedJobsView: React.FC = () => {
  const navigate = useNavigate();
  const { data: jobs = [], error, isPending } = useSavedJobs();
  const deleteJob = useDeleteSavedJob();
  const { results, run, clear } = useRunner();
  const { data: playbooks = [] } = usePlaybooks();
  const { data: schedules = [] } = useSchedules();
  const { data: inventories = [] } = useInventories();
  const { data: waiting = [] } = useWaitingRuns();
  const { data: queued = [] } = useQueuedRuns();
  const username = useSession().authUser?.username;
  const playbookRun = useMutation({
    mutationFn: ({ id, answers }: { id: number; answers: Answers }) =>
      startRun({ saved_job_id: id, answers }),
    onSuccess: (run) => {
      if (run.steps?.length) navigate(`/rollout/${run.id}`);
    },
  });
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<SavedJob | 'new' | null>(null);
  const [rollout, setRollout] = useState<{ job?: SavedJob; copy?: boolean } | null>(null);
  // Links in notifications name a job whose runs to show.
  const [params, setParams] = useSearchParams();
  const history = jobs.find(({ id }) => String(id) === params.get('runs'));
  const [running, setRunning] = useState<SavedJob | null>(null);
  const [copying, setCopying] = useState<SavedJob | null>(null);
  const [scheduling, setScheduling] = useState<SavedJob | null>(null);
  const [deleting, setDeleting] = useState<SavedJob | null>(null);

  const wanted = search.trim().toLowerCase();
  const names = new Map(playbooks.map(({ id, name }) => [id, name]));
  const isScheduled = (job: SavedJob) => schedules.some(({ job_id }) => job_id === job.id);
  const rows = jobs
    .map((job) => ({ job, line: describeJob(job, names, jobs, inventories) }))
    .filter(({ job, line }) =>
      [job.name, job.description, job.owner, line].some((text) =>
        text.toLowerCase().includes(wanted)
      )
    );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Saved jobs</Typography>
        <Stack direction="row" spacing={1}>
          <TransferButtons />
          <Button onClick={() => setRollout({})}>New rollout</Button>
          <Button variant="contained" onClick={() => setEditing('new')}>
            New job
          </Button>
        </Stack>
      </Stack>
      <FreezeNotice />
      {waiting.length > 0 && (
        <Alert severity="warning">
          {waiting.map((run) => (
            <div key={run.id}>
              <Link to={`/rollout/${run.id}`}>{run.name}</Link> waits for an approval.{' '}
              {run.started_by} started it {formatTime(run.created_at)}.
            </div>
          ))}
        </Alert>
      )}
      {queued.length > 0 && (
        <Alert severity="info">
          {queued.map((run) => (
            <div key={run.id}>
              {run.steps?.length ? <Link to={`/rollout/${run.id}`}>{run.name}</Link> : run.name} is
              queued. {run.message} {run.started_by} started it {formatTime(run.created_at)}.
              <CancelRun run={run} />
            </div>
          ))}
        </Alert>
      )}
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {jobs.length > 0
            ? 'No saved jobs match.'
            : 'Nothing saved yet. Save a job here, on the Run page or from a past job.'}{' '}
          {jobs.length === 0 && (
            <HelpLink to="getting-started#save-it-as-a-job">How saved jobs work</HelpLink>
          )}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Saved jobs">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Command</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map(({ job, line }) => (
                <TableRow key={job.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {job.name}
                    {job.description && (
                      <Typography
                        variant="body2"
                        sx={{ color: 'text.secondary', whiteSpace: 'pre-line' }}
                      >
                        {job.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell
                    sx={job.playbook || isRollout(job) ? { overflowWrap: 'anywhere' } : code}
                  >
                    {line}
                  </TableCell>
                  <TableCell>
                    {job.owner}
                    <SharingChips shared={job.shared} teams={job.teams} editedBy={job.edited_by} />
                    {isRollout(job) && <Chip size="small" label="Rollout" sx={{ ml: 1 }} />}
                    {isScheduled(job) && <Chip size="small" label="Scheduled" sx={{ ml: 1 }} />}
                  </TableCell>
                  <TableCell>
                    <Button size="small" onClick={() => setRunning(job)}>
                      Run
                    </Button>
                    <Button size="small" onClick={() => setParams({ runs: String(job.id) })}>
                      Runs
                    </Button>
                    {!isRollout(job) && (
                      <Button
                        size="small"
                        component={Link}
                        to={
                          job.playbook
                            ? `/playbook/${job.playbook.playbook_id}?${job.playbook.version ? `version=${job.playbook.version}&` : ''}job=${job.id}`
                            : runPath(job.command)
                        }
                      >
                        {job.playbook ? 'Open' : 'Open in Run'}
                      </Button>
                    )}
                    {job.owner === username ? (
                      <Button size="small" onClick={() => setScheduling(job)}>
                        Schedule…
                      </Button>
                    ) : (
                      <Button
                        size="small"
                        onClick={() =>
                          isRollout(job) ? setRollout({ job, copy: true }) : setCopying(job)
                        }
                      >
                        Copy
                      </Button>
                    )}
                    {job.editable && (
                      <Button
                        size="small"
                        onClick={() => (isRollout(job) ? setRollout({ job }) : setEditing(job))}
                      >
                        Edit
                      </Button>
                    )}
                    {job.manageable && (
                      <Button size="small" color="error" onClick={() => setDeleting(job)}>
                        Delete
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      <OutputView results={results} onClear={clear} onRun={(command) => void run(command)} />
      {/* A rollout has a page of its own. */}
      {!playbookRun.data?.steps?.length && (
        <RunOutcome
          isPending={playbookRun.isPending}
          error={playbookRun.error}
          run={playbookRun.data}
        />
      )}

      {editing && (
        <SaveJobDialog
          job={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {rollout && <RolloutDialog {...rollout} onClose={() => setRollout(null)} />}
      {history && <JobHistory job={history} onClose={() => setParams({})} />}
      {copying && <SaveJobDialog copy job={copying} onClose={() => setCopying(null)} />}
      {scheduling && <ScheduleDialog jobId={scheduling.id} onClose={() => setScheduling(null)} />}
      {running && (
        <RunJobDialog
          job={running}
          onClose={() => setRunning(null)}
          onRunCommand={(command) => void run(command)}
          onStart={(answers) => playbookRun.mutate({ id: running.id, answers })}
        >
          {running.playbook || isRollout(running) ? (
            <Typography sx={{ overflowWrap: 'anywhere' }}>
              {describeJob(running, names, jobs, inventories)}
            </Typography>
          ) : (
            <Box component="code" sx={code}>
              {formatCommandLine(withInventoryName(running.command, inventories))}
            </Box>
          )}
          {running.playbook?.place === 'master' && (
            <Typography sx={{ mt: 2 }}>
              It runs with the rights of the Salt master, not yours. Tasks for localhost change the
              master itself.
            </Typography>
          )}
        </RunJobDialog>
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          action="Delete"
          color="error"
          disabled={deleteJob.isPending}
          onClose={() => {
            deleteJob.reset();
            setDeleting(null);
          }}
          onConfirm={() => deleteJob.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          <Typography>
            {deleting.shared || deleting.teams.length > 0
              ? 'This removes it for everyone and can’t be undone.'
              : 'This can’t be undone.'}
            {isScheduled(deleting) && ' Its schedules are deleted too.'}
          </Typography>
          {deleteJob.error && <Alert severity="error">{errorMessage(deleteJob.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default SavedJobsView;
