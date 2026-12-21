import { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import { Alert, Stack, Button, Typography, LinearProgress } from '@mui/material';

import { usePlaybookProgress } from 'src/hooks/jid/useMasterRun.ts';
import { stopOnMaster, stopOnRunner } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';
import { formatProgress } from 'src/utils/playbookOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

/** Shows what a playbook on the Salt master, or on a runner, has done so far. */
export default function PlaybookProgress({
  run,
  running,
  runner,
}: {
  run: string;
  running: boolean;
  /** The minion that runs it, if it isn’t the master. */
  runner?: string;
}) {
  const [confirming, setConfirming] = useState(false);
  const { data } = usePlaybookProgress(run, running);
  const stop = useMutation({
    mutationFn: () => (runner ? stopOnRunner(runner, run) : stopOnMaster(run)),
  });

  return (
    <Stack spacing={1}>
      {running && <LinearProgress aria-label="The playbook is running" />}
      <Stack direction="row" spacing={2} sx={{ alignItems: 'center' }}>
        <Typography variant="body2" sx={{ flexGrow: 1 }}>
          {data
            ? `${running ? 'Tasks started' : 'Tasks started before it ended'}: ${data.tasks} · Last change: ${new Date(data.at).toLocaleTimeString()}`
            : running && 'Preparing the playbook…'}
        </Typography>
        {running && (
          <Button
            color="error"
            variant="outlined"
            disabled={stop.isPending || stop.data === true}
            onClick={() => setConfirming(true)}
          >
            {stop.isPending || stop.data ? 'Stopping…' : 'Stop'}
          </Button>
        )}
      </Stack>
      {stop.error && <Alert severity="error">{errorMessage(stop.error)}</Alert>}
      {running && stop.data === false && (
        <Alert severity="warning">
          {runner ? 'The runner' : 'The Salt master'} isn’t running this playbook. If no result
          appears here soon, it was probably restarted during the run, and there won’t be one.
        </Alert>
      )}
      {data && <SaltOutput maxHeight={350} output={formatProgress(data.lines)} />}
      {confirming && (
        <ConfirmDialog
          title="Stop the playbook?"
          action="Stop"
          color="error"
          onClose={() => setConfirming(false)}
          onConfirm={() => {
            setConfirming(false);
            stop.mutate();
          }}
        >
          <Typography>
            No further tasks start. A task that a minion is working on finishes there, and changes
            that were already made stay.
          </Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
}
