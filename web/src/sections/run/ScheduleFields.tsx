import React from 'react';

import Box from '@mui/material/Box';
import Radio from '@mui/material/Radio';
import TextField from '@mui/material/TextField';
import RadioGroup from '@mui/material/RadioGroup';
import FormControlLabel from '@mui/material/FormControlLabel';

import type { Schedule } from './command.ts';

const ScheduleFields: React.FC<{ value: Schedule; onChange: (value: Schedule) => void }> = ({
  value,
  onChange,
}) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
    <TextField
      label="Schedule Name"
      required
      value={value.name}
      onChange={(event) => onChange({ ...value, name: event.target.value })}
    />
    <RadioGroup
      row
      aria-label="Schedule type"
      value={value.type}
      onChange={(event) => onChange({ ...value, type: event.target.value as Schedule['type'] })}
    >
      <FormControlLabel value="once" control={<Radio />} label="Run once" />
      <FormControlLabel value="recurring" control={<Radio />} label="Recurring" />
    </RadioGroup>
    {value.type === 'once' ? (
      <TextField
        label="Run At"
        type="datetime-local"
        value={value.once}
        onChange={(event) => onChange({ ...value, once: event.target.value })}
        helperText="In each minion's local time."
        slotProps={{ inputLabel: { shrink: true } }}
      />
    ) : (
      <TextField
        label="Cron Expression"
        value={value.cron}
        onChange={(event) => onChange({ ...value, cron: event.target.value })}
        helperText="Minute, hour, day, month, weekday. Minions need the croniter Python package."
      />
    )}
  </Box>
);

export default ScheduleFields;
