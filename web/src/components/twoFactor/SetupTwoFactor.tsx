import React, { useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import { useMutation } from '@tanstack/react-query';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import { errorMessage } from 'src/utils/errorMessage.ts';

import type { LoginRequest } from 'src/api/auth.ts';
import { enableTwoFactor, type TwoFactorSetup } from 'src/api/twoFactor.ts';

import CodeField from './CodeField.tsx';
import RecoveryCodes from './RecoveryCodes.tsx';

/** Adds Agartha to an authenticator app, and shows the recovery codes once that worked. */
const SetupTwoFactor: React.FC<{
  setup: TwoFactorSetup;
  credentials: LoginRequest;
  /** The new session exists, and the user has the recovery codes. */
  onDone: () => void;
}> = ({ setup, credentials, onDone }) => {
  const [code, setCode] = useState('');
  const enable = useMutation({
    mutationFn: () => enableTwoFactor({ ...credentials, code }),
    onError: () => setCode(''),
  });

  if (enable.data) return <RecoveryCodes codes={enable.data} onDone={onDone} />;
  return (
    <Stack
      spacing={2}
      component="form"
      onSubmit={(event: React.SyntheticEvent) => {
        event.preventDefault();
        if (code.trim()) enable.mutate();
      }}
    >
      <Typography variant="body2">
        Scan this with an authenticator app on your phone, such as the one that you use for other
        accounts. Then enter the code that it shows.
      </Typography>
      {/* Scanners need dark on light, also in the dark theme. */}
      <Box sx={{ p: 2, bgcolor: '#fff', alignSelf: 'center', lineHeight: 0 }}>
        <QRCodeSVG value={setup.address} size={180} title="QR code for your authenticator app" />
      </Box>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Can’t scan it? Enter this key in the app:{' '}
        <Box component="span" sx={{ fontFamily: 'monospace', color: 'text.primary' }}>
          {setup.secret.match(/.{1,4}/g)?.join(' ')}
        </Box>
      </Typography>
      <CodeField value={code} onChange={setCode} />
      {enable.error && <Alert severity="error">{errorMessage(enable.error)}</Alert>}
      <Button type="submit" variant="contained" disabled={!code.trim() || enable.isPending}>
        Turn on
      </Button>
    </Stack>
  );
};

export default SetupTwoFactor;
