import React from 'react';
import { useMutation } from '@tanstack/react-query';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import AlertTitle from '@mui/material/AlertTitle';
import LinearProgress from '@mui/material/LinearProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { checkRunner, type CheckItem } from './runnerCheck.ts';

const summary = (items: CheckItem[]) => {
  const count = items.filter(({ state }) => state === 'error').length;
  if (count === 0) return 'The runner is ready for playbooks';
  return `The runner isn’t ready: ${count} ${count === 1 ? 'problem' : 'problems'}`;
};

const severity = (items: CheckItem[]) => {
  if (items.some(({ state }) => state === 'error')) return 'error';
  return items.some(({ state }) => state === 'warning') ? 'warning' : 'success';
};

/** Shows which Ansible a runner has, and what it lacks, so that its owners can fix it. */
const RunnerCheck: React.FC<{ runner: string }> = ({ runner }) => {
  const check = useMutation({ mutationFn: () => checkRunner(runner) });
  return (
    <Stack spacing={1}>
      <Button
        variant="outlined"
        disabled={check.isPending}
        onClick={() => check.mutate()}
        sx={{ alignSelf: 'flex-start' }}
      >
        Check runner
      </Button>
      {check.isPending && <LinearProgress aria-label="Checking the runner" />}
      {check.error && <Alert severity="error">{errorMessage(check.error)}</Alert>}
      {check.data && (
        <Alert severity={severity(check.data)} slotProps={{ message: { sx: { minWidth: 0 } } }}>
          <AlertTitle>{summary(check.data)}</AlertTitle>
          <Box component="ul" sx={{ m: 0, pl: 2, overflowWrap: 'anywhere' }}>
            {check.data.map(({ name, state, found, advice, output }) => (
              <li key={name}>
                <strong>{name}:</strong> {found}
                {state !== 'ok' && advice && <div>{advice}</div>}
                {output && (
                  <Box
                    component="pre"
                    sx={{ my: 0.5, maxHeight: 200, overflow: 'auto', whiteSpace: 'pre-wrap' }}
                  >
                    {output}
                  </Box>
                )}
              </li>
            ))}
          </Box>
        </Alert>
      )}
    </Stack>
  );
};

export default RunnerCheck;
