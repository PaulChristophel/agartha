import { useQuery, useMutation } from '@tanstack/react-query';

import {
  Alert,
  Stack,
  Button,
  Dialog,
  Typography,
  DialogTitle,
  DialogActions,
  DialogContent,
  LinearProgress,
} from '@mui/material';

import { isDict } from 'src/utils/ansi.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import { ask, command } from '../playbooks/salt.ts';

// How long to wait, in milliseconds, for minions that may be down.
const PATIENCE = 20_000;

async function findRunning(jid: string, minions: string[]) {
  const answers = await ask(
    command({ tgt: minions.join(','), tgtType: 'list', fun: 'saltutil.find_job', args: [jid] }),
    PATIENCE
  );
  const running = minions.filter((id) => {
    const job = answers[id];
    return isDict(job) && Object.keys(job).length > 0;
  });
  return { running, silent: minions.filter((id) => !isDict(answers[id])) };
}

/** Finds out which minions still work on a job, and stops it there. */
export default function StopJobDialog({
  jid,
  minions,
  onClose,
}: {
  jid: string;
  minions: string[];
  onClose: () => void;
}) {
  const search = useQuery({
    queryKey: queryKeys.jobs.running(jid),
    queryFn: () => findRunning(jid, minions),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const running = search.data?.running ?? [];
  const silent = search.data?.silent ?? [];
  const stop = useMutation({
    mutationFn: async (force: boolean) => {
      await ask(
        command({
          tgt: running.join(','),
          tgtType: 'list',
          fun: force ? 'saltutil.kill_job' : 'saltutil.term_job',
          args: [jid],
        }),
        PATIENCE
      );
      // Programs may need a moment to end.
      await new Promise((resolve) => {
        setTimeout(resolve, 2_000);
      });
      await search.refetch();
      return running;
    },
  });
  const stopped = (stop.data ?? []).filter((id) => !running.includes(id) && !silent.includes(id));
  const busy = search.isFetching || stop.isPending;
  const error = search.error ?? stop.error;

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Stop this job?</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ overflowWrap: 'anywhere' }}>
          {busy && (
            <>
              <Typography>
                {stop.isPending ? 'Stopping the job…' : 'Asking the minions what they still run…'}
              </Typography>
              <LinearProgress aria-label="Waiting for the minions" />
            </>
          )}
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
          {!busy && search.data && (
            <>
              {stopped.length > 0 && (
                <Alert severity="success">Stopped on {stopped.join(', ')}.</Alert>
              )}
              {running.length > 0 && (
                <Typography>
                  {stop.data ? 'It didn’t stop yet on' : 'It still runs on'} {running.join(', ')}.
                  Changes that were already made stay.
                </Typography>
              )}
              {running.length === 0 && stopped.length === 0 && minions.length > silent.length && (
                <Typography>The job doesn’t run any more on the minions that answer.</Typography>
              )}
              {silent.length > 0 && (
                <Typography>No answer from {silent.join(', ')}. They may be down.</Typography>
              )}
            </>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
        {running.length > 0 && (
          <Button
            variant="contained"
            color="error"
            disabled={busy}
            onClick={() => stop.mutate(Boolean(stop.data))}
          >
            {stop.data ? 'Force it to stop' : 'Stop'}
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
}
