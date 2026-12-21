import React from 'react';

import Alert from '@mui/material/Alert';
import Checkbox from '@mui/material/Checkbox';
import FormControlLabel from '@mui/material/FormControlLabel';

interface HostKeyCheckProps {
  /** The kind of key and its fingerprint. */
  fingerprint: string;
  /** Whether another key was trusted before. */
  changed: boolean;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/** Lets the user confirm the key of an SSH server, which is trusted from then on. */
const HostKeyCheck: React.FC<HostKeyCheckProps> = ({ fingerprint, changed, checked, onChange }) => (
  <Alert severity={changed ? 'warning' : 'info'} sx={{ overflowWrap: 'anywhere' }}>
    {changed && 'The server shows another key than before. '}
    The server identified itself with <code>{fingerprint}</code>. Compare this with the fingerprint
    that the server’s operator publishes.
    <br />
    <FormControlLabel
      control={<Checkbox checked={checked} onChange={(event) => onChange(event.target.checked)} />}
      label="The fingerprint is right"
    />
  </Alert>
);

export default HostKeyCheck;
