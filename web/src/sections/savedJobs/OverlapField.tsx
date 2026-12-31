import React from 'react';

import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import type { Overlap } from 'src/hooks/savedJobs/useSavedJobs.ts';

const HELP: Record<Overlap, string> = {
  allow: '',
  refuse: 'Steps of rollouts wait instead.',
  queue: 'The new run starts once the others are done, within 24 hours.',
};

/** Chooses what happens to a run while another one of the same job goes on. */
const OverlapField: React.FC<{ value: Overlap; onChange: (value: Overlap) => void }> = ({
  value,
  onChange,
}) => (
  <TextField
    select
    label="If another run hasn’t finished"
    value={value}
    helperText={HELP[value]}
    onChange={(event) => onChange(event.target.value as Overlap)}
  >
    <MenuItem value="allow">Start it anyway</MenuItem>
    <MenuItem value="queue">Wait for it</MenuItem>
    <MenuItem value="refuse">Don’t start</MenuItem>
  </TextField>
);

export default OverlapField;
