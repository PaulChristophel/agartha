import React from 'react';
import { Link } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import SaltOutput from 'src/components/SaltOutput.tsx';

export interface RunResult {
  id: number;
  command: string;
  submittedAt: number;
  status: 'running' | 'success' | 'error';
  output: string;
  jid?: string;
}

const OutputView: React.FC<{ results: RunResult[]; onClear: () => void }> = ({
  results,
  onClear,
}) => {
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
