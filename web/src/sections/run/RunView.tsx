import React, { lazy, useRef, Suspense, useState } from 'react';

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Typography from '@mui/material/Typography';

import { handleRun } from './handleRun.ts';
import { formatCommandLine } from './cli.ts';
import type { RunCommand } from './command.ts';
import OutputView, { type RunResult } from './OutputView.tsx';

const CLIView = lazy(() => import('./CLIView.tsx'));
const FormattedView = lazy(() => import('./FormattedView.tsx'));

const loading = <Typography sx={{ color: 'text.secondary' }}>Loading run tools…</Typography>;

const RunView: React.FC = () => {
  const [tab, setTab] = useState(0);
  const [results, setResults] = useState<RunResult[]>([]);
  const nextId = useRef(0);

  const run = async (command: RunCommand) => {
    nextId.current += 1;
    const id = nextId.current;
    const entry: RunResult = {
      id,
      command: formatCommandLine(command),
      submittedAt: Date.now(),
      status: 'running',
      output: '',
    };
    setResults((current) => [entry, ...current]);

    let outcome: Partial<RunResult>;
    try {
      outcome = { status: 'success', ...(await handleRun(command)) };
    } catch (error) {
      outcome = {
        status: 'error',
        output: error instanceof Error ? error.message : 'The command failed.',
      };
    }
    setResults((current) =>
      current.map((result) => (result.id === id ? { ...result, ...outcome } : result))
    );
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Box sx={{ p: 3, borderRadius: 1, border: '1px solid #444' }}>
        <Typography variant="h5" gutterBottom>
          Run
        </Typography>
        <Tabs value={tab} onChange={(_event, value: number) => setTab(value)} sx={{ mb: 3 }}>
          <Tab label="Formatted" />
          <Tab label="CLI" />
        </Tabs>
        {/* Stays mounted so that switching tabs keeps what was entered. */}
        <Box hidden={tab !== 0}>
          <Suspense fallback={loading}>
            <FormattedView onRun={(command) => void run(command)} />
          </Suspense>
        </Box>
        {tab === 1 && (
          <Suspense fallback={loading}>
            <CLIView />
          </Suspense>
        )}
      </Box>
      {tab === 0 && <OutputView results={results} onClear={() => setResults([])} />}
    </Box>
  );
};

export default RunView;
