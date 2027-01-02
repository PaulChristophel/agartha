import React from 'react';

import Alert from '@mui/material/Alert';

import type { RecoveredMinion } from 'src/hooks/runs/useRuns.ts';

/** Names the minions that didn’t answer before a playbook, which its result wouldn’t tell. */
const RecoveredMinions: React.FC<{ minions?: RecoveredMinion[] }> = ({ minions = [] }) =>
  minions.length > 0 && (
    <Alert severity="warning" sx={{ mt: 1, overflowWrap: 'anywhere' }}>
      <div>These minions didn’t answer at first:</div>
      {minions.map(({ minion, how, message }) => (
        <div key={minion}>
          {minion}:{' '}
          {how === 'restart'
            ? 'Answers again after a restart.'
            : `Ansible connects over SSH instead. ${message}`}
        </div>
      ))}
    </Alert>
  );

export default RecoveredMinions;
