import React from 'react';
import { Link } from 'react-router-dom';

import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';

import type { RunHistory } from 'src/hooks/runs/useRuns.ts';

import formatTime from 'src/utils/formatTime.ts';
import { recapSummary } from 'src/utils/hostRecaps.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HostRecaps from 'src/components/HostRecaps.tsx';
import RecoveredMinions from 'src/components/RecoveredMinions.tsx';

import RunState from './RunState.tsx';
import CancelRun from './CancelRun.tsx';
import { describeTrigger } from './timing.ts';

interface HistoryDialogProps {
  name: string;
  history: RunHistory;
  /** Tells which runs are missing here. */
  note?: string;
  onClose: () => void;
}

const HistoryDialog: React.FC<HistoryDialogProps> = ({ name, history, note, onClose }) => {
  const { data, error, hasNextPage, isFetchingNextPage, fetchNextPage } = history;
  const runs = data?.pages.flat();
  return (
    <Dialog open fullWidth maxWidth="lg" onClose={onClose}>
      <DialogTitle>Runs of {name}</DialogTitle>
      <DialogContent>
        {error && <Alert severity="error">{errorMessage(error)}</Alert>}
        {!runs && !error && <CircularProgress color="success" />}
        {runs?.length === 0 && <Typography>It hasn’t run yet.</Typography>}
        {runs && runs.length > 0 && (
          <Table size="small" aria-label="Runs">
            <TableHead>
              <TableRow>
                <TableCell>Started</TableCell>
                <TableCell>By</TableCell>
                <TableCell>Result</TableCell>
                <TableCell>Job</TableCell>
                <TableCell>Details</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {runs.map((run) => (
                <TableRow key={run.id}>
                  <TableCell>{formatTime(run.created_at)}</TableCell>
                  <TableCell>{run.started_by}</TableCell>
                  <TableCell>
                    <RunState state={run.state} />
                  </TableCell>
                  <TableCell>
                    {run.jid && <Link to={`/job/${run.jid}`}>{run.jid}</Link>}
                    {run.steps && run.steps.length > 0 && (
                      <Link to={`/rollout/${run.id}`}>{run.steps.length} steps</Link>
                    )}
                  </TableCell>
                  <TableCell sx={{ overflowWrap: 'anywhere', whiteSpace: 'pre-line' }}>
                    {run.trigger && <div>After {describeTrigger(run.trigger)}</div>}
                    {run.waiting_since && <div>Waits for an approval</div>}
                    {run.message && <div>{run.message}</div>}
                    <CancelRun run={run} />
                    {run.problems.map(({ minion, message }) => (
                      <div key={`${minion} ${message}`}>
                        {minion}: {message}
                      </div>
                    ))}
                    <RecoveredMinions minions={run.recovered} />
                    {run.hosts && run.hosts.length > 0 && (
                      <details>
                        <summary>{recapSummary(run.hosts)}</summary>
                        <HostRecaps hosts={run.hosts} />
                      </details>
                    )}
                    {run.notification_error && (
                      <Alert severity="warning">
                        Not everyone was notified. {run.notification_error}
                      </Alert>
                    )}
                    {run.report_error && (
                      <Alert severity="warning">
                        The commit doesn’t show the result. {run.report_error}
                      </Alert>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        {hasNextPage && (
          <Button sx={{ mt: 1 }} disabled={isFetchingNextPage} onClick={() => void fetchNextPage()}>
            {isFetchingNextPage ? 'Loading…' : 'Load older runs'}
          </Button>
        )}
        <Typography variant="body2" sx={{ mt: 2, color: 'text.secondary' }}>
          Runs are kept for 90 days. {note}
        </Typography>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default HistoryDialog;
