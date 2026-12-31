import React from 'react';

import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';

import { type Run, useStopRollout } from 'src/hooks/runs/useRuns.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

/** Takes a run out of the queue, for those who may. */
const CancelRun: React.FC<{ run: Run }> = ({ run }) => {
  const stop = useStopRollout();
  if (run.state !== 'queued' || !run.manageable) return null;
  return (
    <>
      <Button
        size="small"
        color="error"
        aria-label={`Cancel ${run.name}`}
        disabled={stop.isPending || stop.isSuccess}
        onClick={() => stop.mutate(run.id)}
      >
        Cancel
      </Button>
      {stop.error && <Alert severity="error">{errorMessage(stop.error)}</Alert>}
    </>
  );
};

export default CancelRun;
