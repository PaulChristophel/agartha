import React, { useState } from 'react';
import { Link } from 'react-router-dom';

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

import {
  useSavedJobs,
  type SavedJob,
  useDeleteSavedJob,
} from 'src/hooks/savedJobs/useSavedJobs.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { runPath } from '../run/form.ts';
import OutputView from '../run/OutputView.tsx';
import SaveJobDialog from './SaveJobDialog.tsx';
import { useRunner } from '../run/useRunner.ts';
import { formatCommandLine } from '../run/cli.ts';

const code = { fontFamily: 'monospace', fontSize: 14, overflowWrap: 'anywhere' } as const;

const SavedJobsView: React.FC = () => {
  const { data: jobs = [], error, isPending } = useSavedJobs();
  const deleteJob = useDeleteSavedJob();
  const { results, run, clear } = useRunner();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<SavedJob | 'new' | null>(null);
  const [running, setRunning] = useState<SavedJob | null>(null);
  const [deleting, setDeleting] = useState<SavedJob | null>(null);

  const wanted = search.trim().toLowerCase();
  const rows = jobs
    .map((job) => ({ job, line: formatCommandLine(job.command) }))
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
                  <TableCell sx={code}>{line}</TableCell>
                  <TableCell>
                    {job.owner}
                    {job.shared && <Chip size="small" label="Shared" sx={{ ml: 1 }} />}
                  </TableCell>
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>
                    <Button size="small" onClick={() => setRunning(job)}>
                      Run
                    </Button>
                    <Button size="small" component={Link} to={runPath(job.command)}>
                      Open in Run
                    </Button>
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
      <OutputView results={results} onClear={clear} />

      {editing && (
        <SaveJobDialog
          job={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {running && (
        <ConfirmDialog
          title={`Run ${running.name}?`}
          action="Run"
          onClose={() => setRunning(null)}
          onConfirm={() => {
            void run(running.command);
            setRunning(null);
          }}
        >
          <Box component="code" sx={code}>
            {formatCommandLine(running.command)}
          </Box>
        </ConfirmDialog>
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
          </Typography>
          {deleteJob.error && <Alert severity="error">{errorMessage(deleteJob.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default SavedJobsView;
