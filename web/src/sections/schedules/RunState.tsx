import React from 'react';

import Chip from '@mui/material/Chip';

import type { Run } from 'src/hooks/runs/useRuns.ts';

const STATES = {
  queued: { label: 'Queued', color: 'default' },
  starting: { label: 'Starting', color: 'info' },
  running: { label: 'Running', color: 'info' },
  succeeded: { label: 'Successful', color: 'success' },
  failed: { label: 'Failed', color: 'error' },
  missed: { label: 'Missed', color: 'warning' },
} as const;

const RunState: React.FC<{ state: Run['state'] }> = ({ state }) => (
  <Chip size="small" {...STATES[state]} />
);

export default RunState;
