import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';

import { downloadBlob } from 'src/utils/downloadBlob.ts';

/** Shows new recovery codes, which can’t be shown again. */
const RecoveryCodes: React.FC<{ codes: string[]; onDone: () => void }> = ({ codes, onDone }) => {
  const [copied, setCopied] = useState(false);
  const text = `${codes.join('\n')}\n`;
  return (
    <Stack spacing={2}>
      <Alert severity="warning">
        Keep these recovery codes somewhere safe, such as a password manager. Each one signs you in
        once if you lose your authenticator app. They can’t be shown again.
      </Alert>
      <Box
        component="ul"
        aria-label="Recovery codes"
        sx={{
          m: 0,
          p: 0,
          gap: 0.5,
          display: 'grid',
          listStyle: 'none',
          fontFamily: 'monospace',
          gridTemplateColumns: 'repeat(auto-fill, minmax(170px, 1fr))',
        }}
      >
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </Box>
      <Stack direction="row" spacing={1}>
        <Button
          onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true))}
        >
          {copied ? 'Copied' : 'Copy'}
        </Button>
        <Button
          onClick={() =>
            downloadBlob(new Blob([text], { type: 'text/plain' }), 'agartha-recovery-codes.txt')
          }
        >
          Download
        </Button>
      </Stack>
      <Button variant="contained" onClick={onDone}>
        I have saved them
      </Button>
    </Stack>
  );
};

export default RecoveryCodes;
