import React from 'react';

import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import { STATUSES, STATUS_NAMES } from './status.ts';

interface ConformitySearchProps {
  minionID: string;
  setMinionID: (value: string) => void;
  status: string;
  since: string;
  until: string;
  setFilter: (name: 'status' | 'since' | 'until', value: string) => void;
  /** Whether filters outside of this form apply. */
  isFiltered: boolean;
  onClear: () => void;
}

const ConformitySearch: React.FC<ConformitySearchProps> = ({
  minionID,
  setMinionID,
  status,
  since,
  until,
  setFilter,
  isFiltered,
  onClear,
}) => (
  <Box
    sx={{
      display: 'flex',
      flexWrap: 'wrap',
      alignItems: 'center',
      gap: 2,
      padding: 2,
      bgcolor: 'background.paper',
      borderRadius: 1,
      boxShadow: 1,
      mb: 2,
    }}
  >
    <TextField
      label="Minion ID"
      value={minionID}
      onChange={(event) => setMinionID(event.target.value)}
      sx={{ flex: '1 1 220px' }}
    />
    <TextField
      select
      label="Status"
      value={status}
      onChange={(event) => setFilter('status', event.target.value)}
      slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
      sx={{ flex: '1 1 160px' }}
    >
      <MenuItem value="">All</MenuItem>
      {STATUS_NAMES.map((name) => (
        <MenuItem key={name} value={name}>
          {STATUSES[name].label}
        </MenuItem>
      ))}
    </TextField>
    <TextField
      label="Checked in after"
      type="datetime-local"
      value={since}
      onChange={(event) => setFilter('since', event.target.value)}
      slotProps={{ inputLabel: { shrink: true } }}
      sx={{ flex: '1 1 220px' }}
    />
    <TextField
      label="Checked in before"
      type="datetime-local"
      value={until}
      onChange={(event) => setFilter('until', event.target.value)}
      slotProps={{ inputLabel: { shrink: true } }}
      sx={{ flex: '1 1 220px' }}
    />
    <Button onClick={onClear} disabled={!isFiltered && !minionID && !status && !since && !until}>
      Clear filters
    </Button>
  </Box>
);

export default ConformitySearch;
