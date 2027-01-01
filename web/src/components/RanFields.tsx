import React from 'react';

import Tooltip from '@mui/material/Tooltip';
import TextField from '@mui/material/TextField';

const hoverHelpProps = {
  arrow: true,
  placement: 'top' as const,
  enterDelay: 700,
  enterNextDelay: 700,
  leaveDelay: 0,
  disableFocusListener: true,
  disableInteractive: true,
};

interface FieldProps {
  value: string;
  onChange: (value: string) => void;
}

/** Filters a list by the function that ran. */
export const FunctionFilter: React.FC<FieldProps> = ({ value, onChange }) => (
  <Tooltip
    {...hoverHelpProps}
    title="Filter by the start of the function's name. Use * for any text, such as *.sls."
  >
    <TextField
      label="Function"
      placeholder="state.apply"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      sx={{ flex: '1 1 220px' }}
    />
  </Tooltip>
);

/** Filters a list by what the function was given. */
export const ArgumentsFilter: React.FC<FieldProps> = ({ value, onChange }) => (
  <Tooltip
    {...hoverHelpProps}
    title="Filter by words in the function's arguments, such as the name of a state. All of them have to be there, in any order. Write keyword arguments as test=True."
  >
    <TextField
      label="Arguments"
      placeholder="webserver test=True"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      sx={{ flex: '1 1 220px' }}
    />
  </Tooltip>
);
