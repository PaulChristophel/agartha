import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';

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

import { startRun } from 'src/hooks/runs/useRuns.ts';
import { usePlaybooks } from 'src/hooks/playbooks/usePlaybooks.ts';
import { useSchedules } from 'src/hooks/schedules/useSchedules.ts';
import {
  useSavedJobs,
  type SavedJob,
  useDeleteSavedJob,
} from 'src/hooks/savedJobs/useSavedJobs.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { runPath } from '../run/form.ts';
import RunJobDialog from './RunJobDialog.tsx';
import OutputView from '../run/OutputView.tsx';
import SaveJobDialog from './SaveJobDialog.tsx';
import { useRunner } from '../run/useRunner.ts';
import { formatCommandLine } from '../run/cli.ts';
import type { Answers } from '../survey/survey.ts';
import RunOutcome from '../playbooks/RunOutcome.tsx';
import ScheduleDialog from '../schedules/ScheduleDialog.tsx';

const code = { fontFamily: 'monospace', fontSize: 14, overflowWrap: 'anywhere' } as const;

/** Describes a job in one line: a command, or a playbook with where it runs. */
function describeJob({ command, playbook }: SavedJob, names: Map<number, string>): string {
  if (!playbook) return formatCommandLine(command);
  return [
    `${names.get(playbook.playbook_id) ?? `Playbook ${playbook.playbook_id}`},`,
    playbook.version ? `version ${playbook.version},` : 'latest version,',
    `on ${playbook.tgtType === 'glob' ? '' : `${playbook.tgtType} `}${playbook.tgt}`,
    ...(playbook.place === 'master' ? ['from the Salt master'] : []),
    ...(playbook.check ? ['(check only)'] : []),
  ].join(' ');
}

const SavedJobsView: React.FC = () => {
  const { data: jobs = [], error, isPending } = useSavedJobs();
  const deleteJob = useDeleteSavedJob();
  const { results, run, clear } = useRunner();
  const { data: playbooks = [] } = usePlaybooks();
  const { data: schedules = [] } = useSchedules();
  const username = useSession().authUser?.username;
  const playbookRun = useMutation({
    mutationFn: ({ id, answers }: { id: number; answers: Answers }) =>
      startRun({ saved_job_id: id, answers }),
  });
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<SavedJob | 'new' | null>(null);
  const [running, setRunning] = useState<SavedJob | null>(null);
  const [copying, setCopying] = useState<SavedJob | null>(null);
  const [scheduling, setScheduling] = useState<SavedJob | null>(null);
  const [deleting, setDeleting] = useState<SavedJob | null>(null);

  const wanted = search.trim().toLowerCase();
  const names = new Map(playbooks.map(({ id, name }) => [id, name]));
  const isScheduled = (job: SavedJob) => schedules.some(({ job_id }) => job_id === job.id);
  const rows = jobs
    .map((job) => ({ job, line: describeJob(job, names) }))
    .filter(({ job, line }) =>
      [job.name, job.description, job.owner, line].some((text) =>
        text.toLowerCase().includes(wanted)
      )
    );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Saved jobs</Typography>
        <Button variant="contained" onClick={() => setEditing('new')}>
          New job
        </Button>
      </Stack>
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
            : 'Nothing saved yet. Save a job here, on the Run page or from a past job.'}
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
                  <TableCell sx={job.playbook ? { overflowWrap: 'anywhere' } : code}>
                    {line}
                  </TableCell>
                  <TableCell>
                    {job.owner}
                    {job.shared && <Chip size="small" label="Shared" sx={{ ml: 1 }} />}
                    {isScheduled(job) && <Chip size="small" label="Scheduled" sx={{ ml: 1 }} />}
                  </TableCell>
                  <TableCell>
                    <Button size="small" onClick={() => setRunning(job)}>
                      Run
                    </Button>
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
                    {job.owner === username ? (
                      <Button size="small" onClick={() => setScheduling(job)}>
                        Schedule…
                      </Button>
                    ) : (
                      <Button size="small" onClick={() => setCopying(job)}>
                        Copy
                      </Button>
                    )}
                    {job.editable && (
                      <>
                        <Button size="small" onClick={() => setEditing(job)}>
                          Edit
                        </Button>
                        <Button size="small" color="error" onClick={() => setDeleting(job)}>
                          Delete
                        </Button>
                      </>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      <OutputView results={results} onClear={clear} onRun={(command) => void run(command)} />
      <RunOutcome
        isPending={playbookRun.isPending}
        error={playbookRun.error}
        run={playbookRun.data}
      />

      {editing && (
        <SaveJobDialog
          job={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {copying && <SaveJobDialog copy job={copying} onClose={() => setCopying(null)} />}
      {scheduling && <ScheduleDialog jobId={scheduling.id} onClose={() => setScheduling(null)} />}
      {running && (
        <RunJobDialog
          job={running}
          onClose={() => setRunning(null)}
          onRunCommand={(command) => void run(command)}
          onRunPlaybook={(answers) => playbookRun.mutate({ id: running.id, answers })}
        >
          {running.playbook ? (
            <Typography sx={{ overflowWrap: 'anywhere' }}>{describeJob(running, names)}</Typography>
          ) : (
            <Box component="code" sx={code}>
              {formatCommandLine(running.command)}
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
            {deleting.shared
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
