import { Link } from 'react-router-dom';
import { useState, useEffect, type ReactNode } from 'react';

import {
  Box,
  Chip,
  Stack,
  Alert,
  Table,
  Button,
  MenuItem,
  TableRow,
  TextField,
  TableBody,
  TableCell,
  TableHead,
  Typography,
  TableContainer,
  LinearProgress,
  TablePagination,
  CircularProgress,
} from '@mui/material';

import { useJobOutput } from 'src/hooks/jid/useJobOutput.ts';
import { useMasterRun } from 'src/hooks/jid/useMasterRun.ts';
import useJobDetails, { type JobReturn } from 'src/hooks/jid/useJobDetails.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';
import { unwrapSsh, formatMinion, formatPayload, isStateFunction } from 'src/utils/saltOutput.ts';
import {
  masterRunOf,
  runnerRunOf,
  isInterrupted,
  formatMasterRun,
} from 'src/utils/playbookOutput.ts';

import { isApiError } from 'src/api/client.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import PillarHidden from 'src/components/PillarHidden.tsx';

import JobActions from './JobActions.tsx';
import { pendingMinions } from './pastJob.ts';
import PlaybookProgress from './PlaybookProgress.tsx';

function timestamp(value: string | null) {
  if (!value) return 'Unknown';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? 'Unknown' : date.toLocaleString();
}

function Payload({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <Box component="details" onToggle={(event) => setOpen(event.currentTarget.open)} sx={{ my: 1 }}>
      <Box component="summary" sx={{ cursor: 'pointer' }}>
        {label}
      </Box>
      {open && children}
    </Box>
  );
}

const statusOf = (row?: JobReturn) => (row ? (row.success ? 'successful' : 'failed') : 'pending');

const STATUS = {
  successful: { color: 'success', label: 'Successful' },
  failed: { color: 'error', label: 'Failed' },
  pending: { color: 'default', label: 'No return' },
} as const;

/** Loads the output of a minion once it is shown, because jobs can have many large ones. */
function MinionOutput({
  jid,
  row,
  field,
  format = formatPayload,
}: {
  jid: string;
  row: JobReturn;
  field: 'return' | 'full_ret';
  format?: (value: unknown) => string;
}) {
  const { data, error, isPending, isFetching, refetch } = useJobOutput(jid, row, field);
  if (isPending) return <CircularProgress size={20} aria-label="Loading the output" />;
  if (error) {
    return (
      <Alert
        severity="error"
        action={
          <Button color="inherit" size="small" disabled={isFetching} onClick={() => void refetch()}>
            Try again
          </Button>
        }
      >
        Couldn’t load the output: {errorMessage(error)}
      </Alert>
    );
  }
  return <SaltOutput name={`${row.id}-${jid}`} maxHeight={350} output={format(data)} data={data} />;
}

export default function JobDetailsPanel({
  jid,
  submittedAt,
  onMaster = false,
}: {
  jid: string;
  submittedAt?: number;
  /** Whether the job runs on the Salt master rather than on minions. */
  onMaster?: boolean;
}) {
  const [missing, setMissing] = useState(false);
  const { data: started } = useMasterRun(jid, onMaster || missing, onMaster);
  const { data, error, isPending, isFetching, refetch, refreshInterval } = useJobDetails(
    jid,
    started ? new Date(started.startedAt).getTime() : submittedAt,
    onMaster || Boolean(started)
  );
  // Salt doesn't know jobs on the master by their ID before they finish, but their events tell.
  const notFound = isApiError(error) && error.status === 404;
  useEffect(() => {
    if (notFound) setMissing(true);
  }, [notFound]);
  useEffect(() => {
    if (notFound && started) void refetch();
  }, [notFound, started, refetch]);
  const running = isPending && (onMaster || Boolean(started));
  const finished = data && masterRunOf(data.returns[0]?.return);
  const interrupted = finished && isInterrupted(finished) ? finished.run : undefined;
  const onRunner = data && runnerRunOf(data.load);
  const runnerReturn = data?.returns[0];
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(0);
  // Minions that were targeted but never answered are listed too, without a return.
  const minions: { id: string; row?: JobReturn }[] = data
    ? [
        ...data.returns.map((row) => ({ id: row.id, row })),
        ...pendingMinions(data).map((id) => ({ id })),
      ].sort((a, b) => (a.id < b.id ? -1 : Number(a.id > b.id)))
    : [];
  const rows = minions.filter(
    ({ id, row }) =>
      id.toLowerCase().includes(search.toLowerCase()) &&
      (status === 'all' || status === statusOf(row))
  );
  const currentPage = Math.min(page, Math.max(0, Math.ceil(rows.length / 25) - 1));

  return (
    <Stack spacing={2} sx={{ p: 2 }}>
      <Stack
        direction="row"
        spacing={2}
        sx={{
          alignItems: 'center',
        }}
      >
        <Button onClick={() => void refetch()} disabled={isFetching}>
          Refresh
        </Button>
        <Typography
          variant="body2"
          sx={{
            color: 'text.secondary',
          }}
        >
          {isFetching
            ? 'Updating…'
            : refreshInterval
              ? `Refreshes every ${refreshInterval / 1000} seconds while visible.`
              : 'Automatic refresh paused. Refresh to check for new returns.'}
        </Typography>
      </Stack>
      {isPending && !running && (
        <Stack
          direction="row"
          spacing={2}
          sx={{
            alignItems: 'center',
          }}
        >
          <CircularProgress size={24} />
          <Typography>{submittedAt ? 'Waiting for job data…' : 'Loading job details…'}</Typography>
        </Stack>
      )}
      {running && (
        <Typography>
          Job <Link to={`/job/${jid}`}>{jid}</Link> is running on the Salt master. Its output
          appears when it finishes. You can leave this page and open the job again later.
        </Typography>
      )}
      {running && started?.run && <PlaybookProgress running run={started.run} />}
      {interrupted && <PlaybookProgress running={false} run={interrupted} />}
      {error && (
        <Alert severity="error">
          {data
            ? 'Could not refresh. Showing previously loaded results.'
            : `Could not load job details: ${error.message}`}
        </Alert>
      )}
      {data && (
        <>
          <JobActions job={data} />
          {onRunner && (!runnerReturn || isInterrupted({ result: runnerReturn.return })) && (
            <PlaybookProgress
              running={!runnerReturn}
              run={onRunner.run}
              runner={data.targets?.[0]}
            />
          )}
          <Stack
            direction="row"
            useFlexGap
            sx={{
              flexWrap: 'wrap',
              gap: 1,
            }}
          >
            {data.salt_ssh && <Chip color="info" variant="outlined" label="salt-ssh" />}
            {data.started_by && <Chip label={`Started by: ${data.started_by}`} />}
            <Chip label={`Targeted: ${data.targeted_count ?? 'Unknown'}`} />
            <Chip label={`Returned: ${data.returned_count}`} />
            <Chip
              color="success"
              variant="outlined"
              label={`Successful: ${data.successful_count}`}
            />
            <Chip
              color={data.failed_count ? 'error' : 'default'}
              variant="outlined"
              label={`Failed: ${data.failed_count}`}
            />
            <Chip label={`No return received: ${data.pending_count ?? 'Unknown'}`} />
          </Stack>
          {data.targeted_count !== null &&
            data.targeted_count > 0 &&
            data.pending_count !== null && (
              <Box>
                <Typography variant="body2">
                  Target returns received:{' '}
                  {Math.round(
                    (100 * Math.max(0, data.targeted_count - data.pending_count)) /
                      data.targeted_count
                  )}
                  %
                </Typography>
                <LinearProgress
                  aria-label="Target returns received"
                  variant="determinate"
                  value={Math.min(
                    100,
                    Math.max(
                      0,
                      (100 * (data.targeted_count - data.pending_count)) / data.targeted_count
                    )
                  )}
                />
              </Box>
            )}
          <Typography variant="body2">
            Job recorded: {timestamp(data.started_at)} · Last return recorded:{' '}
            {timestamp(data.last_return_at)}
          </Typography>
          <Typography
            variant="body2"
            sx={{
              color: 'text.secondary',
            }}
          >
            Success reflects the stored return status. Missing returns do not indicate whether a
            minion is still running.
          </Typography>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
            <TextField
              size="small"
              label="Search minion ID"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setPage(0);
              }}
            />
            <TextField
              select
              size="small"
              label="Status"
              value={status}
              sx={{ minWidth: 170 }}
              onChange={(event) => {
                setStatus(event.target.value);
                setPage(0);
              }}
            >
              <MenuItem value="all">All minions</MenuItem>
              <MenuItem value="successful">Successful</MenuItem>
              <MenuItem value="failed">Failed</MenuItem>
              <MenuItem value="pending">No return</MenuItem>
            </TextField>
          </Stack>
          <TableContainer>
            <Table size="small" aria-label="Job minion returns">
              <TableHead>
                <TableRow>
                  <TableCell>Minion ID</TableCell>
                  <TableCell>Status</TableCell>
                  <TableCell>Return recorded</TableCell>
                  <TableCell>Details</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {rows.slice(currentPage * 25, (currentPage + 1) * 25).map(({ id, row }) => (
                  <TableRow key={id}>
                    <TableCell sx={{ overflowWrap: 'anywhere' }}>{id}</TableCell>
                    <TableCell>
                      <Chip size="small" {...STATUS[statusOf(row)]} />
                    </TableCell>
                    <TableCell>{row ? timestamp(row.alter_time) : '–'}</TableCell>
                    <TableCell>
                      {row?.pillar_hidden && (
                        <PillarHidden>
                          This return contains pillar that Salt doesn’t let you read.
                        </PillarHidden>
                      )}
                      {row && !row.pillar_hidden && (
                        <>
                          <Payload label="Return">
                            <MinionOutput
                              jid={jid}
                              row={row}
                              field="return"
                              format={(value) =>
                                onRunner?.playbook || onRunner?.adHoc
                                  ? formatMasterRun(row.id, { result: value })
                                  : formatMinion(
                                      row.id,
                                      data.salt_ssh ? unwrapSsh(value) : value,
                                      isStateFunction(row.fun)
                                    )
                              }
                            />
                          </Payload>
                          <Payload label="Full return">
                            <MinionOutput jid={jid} row={row} field="full_ret" />
                          </Payload>
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
          {!rows.length && (
            <Typography>
              {minions.length ? 'No minions match these filters.' : 'No returns received yet.'}
            </Typography>
          )}
          {rows.length > 25 && (
            <TablePagination
              component="div"
              count={rows.length}
              page={currentPage}
              rowsPerPage={25}
              rowsPerPageOptions={[25]}
              onPageChange={(_, next) => setPage(next)}
            />
          )}
          <Payload label="Original job load">
            <SaltOutput maxHeight={350} output={formatPayload(data.load)} data={data.load} />
          </Payload>
        </>
      )}
    </Stack>
  );
}
