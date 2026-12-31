import React from 'react';

import TextField from '@mui/material/TextField';

/** Takes a code from the authenticator app, or a recovery code. */
const CodeField: React.FC<{
  value: string;
  onChange: (code: string) => void;
  /** Whether recovery codes work here too. */
  recovery?: boolean;
}> = ({ value, onChange, recovery = false }) => (
  <TextField
    autoFocus
    label="Code"
    value={value}
    onChange={(event) => onChange(event.target.value)}
    helperText={
      recovery
        ? 'From your authenticator app. If you don’t have it, use a recovery code.'
        : 'The 6 digits that the app shows for Agartha.'
    }
    slotProps={{
      htmlInput: {
        name: 'code',
        autoComplete: 'one-time-code',
        inputMode: recovery ? 'text' : 'numeric',
        autoCapitalize: 'none',
        spellCheck: false,
        maxLength: 40,
      },
    }}
  />
);

export default CodeField;
