import React from 'react';
import { Link } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import SaltOutput from 'src/components/SaltOutput.tsx';

import type { RunCommand } from './command.ts';

export interface RunResult {
  id: number;
  command: string;
  submittedAt: number;
  status: 'running' | 'success' | 'error';
  output: string;
  jid?: string;
  /** The command again, on the minions where it failed. */
  retry?: RunCommand & { retryOf: number };
}

interface OutputViewProps {
  results: RunResult[];
  onClear: () => void;
  /** Runs a command, to retry one where it failed. */
  onRun?: (command: RunCommand) => void;
}

const OutputView: React.FC<OutputViewProps> = ({ results, onClear, onRun }) => {
  if (results.length === 0) return null;

  return (
    <Box
      sx={{
        p: 3,
        borderRadius: 1,
        border: 1,
        borderColor: 'text.secondary',
        width: '100%',
        minWidth: 0,
      }}
    >
      <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 2 }}>
        <Typography variant="h5">Results</Typography>
        <Button onClick={onClear}>Clear</Button>
      </Box>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
        {results.map((result) => (
          <Box key={result.id} sx={{ minWidth: 0 }}>
            <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1, mb: 1 }}>
              <Typography
                component="code"
                sx={{ fontFamily: 'monospace', fontSize: 14, wordBreak: 'break-word' }}
              >
                {result.command}
              </Typography>
              {result.jid && (
                <Button
                  size="small"
                  component={Link}
                  to={`/job/${encodeURIComponent(result.jid)}`}
                  state={{ submittedAt: result.submittedAt }}
                >
                  View job {result.jid}
                </Button>
              )}
              {result.retry && onRun && (
                <Button
                  size="small"
                  color="warning"
                  variant="outlined"
                  onClick={() => {
                    const { retryOf: _count, ...command } = result.retry!;
                    onRun(command);
                  }}
                >
                  Retry on {result.retry.retryOf} failed{' '}
                  {result.retry.retryOf === 1 ? 'minion' : 'minions'}
                </Button>
              )}
            </Box>
            {result.status === 'running' && <LinearProgress aria-label="Waiting for results" />}
            {result.status === 'error' && <Alert severity="error">{result.output}</Alert>}
            {result.status === 'success' && <SaltOutput output={result.output} />}
          </Box>
        ))}
      </Box>
    </Box>
  );
};

export default OutputView;
