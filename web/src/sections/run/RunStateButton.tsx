import React from 'react';
import { Link } from 'react-router-dom';

import Button from '@mui/material/Button';
import Tooltip from '@mui/material/Tooltip';

import { runPath } from './form.ts';

interface RunStateButtonProps {
  minions: string[];
  /** The ID of the state in its SLS file. */
  stateID: unknown;
  sls: unknown;
}

/** Opens the Run page with a single state filled in, as a test first. */
const RunStateButton: React.FC<RunStateButtonProps> = ({ minions, stateID, sls }) => {
  // Salt needs both to find the state.
  if (typeof stateID !== 'string' || typeof sls !== 'string') return null;
  if (!stateID || !sls || minions.length === 0) return null;
  const path = runPath({
    client: 'local',
    async: false,
    batch: '',
    timeout: '',
    tgt: minions.join(','),
    tgtType: 'list',
    fun: 'state.sls_id',
    args: [stateID, sls],
    kwargs: { test: true },
  });
  return (
    <Tooltip
      describeChild
      title="Opens the Run page, with a test first. Salt also runs the states that this one requires."
    >
      <Button size="small" variant="outlined" component={Link} to={path}>
        Run this state
      </Button>
    </Tooltip>
  );
};

export default RunStateButton;
