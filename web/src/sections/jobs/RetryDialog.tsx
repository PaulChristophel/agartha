import {
  Alert,
  Stack,
  Button,
  Dialog,
  Typography,
  DialogTitle,
  DialogActions,
  DialogContent,
} from '@mui/material';

import { errorMessage } from 'src/utils/errorMessage.ts';

import NameList from 'src/components/NameList.tsx';

/** Asks before a job starts again, and whether to include the minions that never answered. */
export default function RetryDialog({
  failed,
  pending,
  busy,
  error,
  onRetry,
  onClose,
}: {
  failed: string[];
  /** The minions without a return, which may still work on the job. */
  pending: string[];
  busy: boolean;
  error: unknown;
  onRetry: (targets: string[]) => void;
  onClose: () => void;
}) {
  const all = [...failed, ...pending].sort();
  const both = failed.length > 0 && pending.length > 0;
  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Run this job again?</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ overflowWrap: 'anywhere' }}>
          <Typography>It starts again with the same options, but only on these:</Typography>
          {failed.length > 0 && (
            <div>
              <Typography variant="subtitle2">Failed: {failed.length}</Typography>
              <NameList names={failed} />
            </div>
          )}
          {pending.length > 0 && (
            <div>
              <Typography variant="subtitle2">No return: {pending.length}</Typography>
              <NameList names={pending} />
            </div>
          )}
          {pending.length > 0 && (
            <Alert severity="warning">
              Minions without a return may be offline, or still running this job. If they are, they
              could run it twice.
            </Alert>
          )}
          {Boolean(error) && <Alert severity="error">{errorMessage(error)}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        {both && (
          <Button disabled={busy} onClick={() => onRetry(all)}>
            Retry on all {all.length}
          </Button>
        )}
        <Button
          variant="contained"
          color="warning"
          disabled={busy}
          onClick={() => onRetry(both ? failed : all)}
        >
          {busy ? 'Starting…' : both ? `Retry on ${failed.length} failed` : 'Retry'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
