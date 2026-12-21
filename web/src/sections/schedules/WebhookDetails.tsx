import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import { webhookAddress } from './timing.ts';

export const CopyField: React.FC<{ label: string; value: string }> = ({ label, value }) => {
  const [copied, setCopied] = useState(false);
  return (
    <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
      <TextField
        fullWidth
        label={label}
        value={value}
        slotProps={{ htmlInput: { readOnly: true, style: { fontFamily: 'monospace' } } }}
        onFocus={(event) => event.target.select()}
      />
      <Button
        aria-label={`Copy ${label.toLowerCase()}`}
        onClick={() => void navigator.clipboard.writeText(value).then(() => setCopied(true))}
      >
        {copied ? 'Copied' : 'Copy'}
      </Button>
    </Stack>
  );
};

/** Shows what to enter in the Git server. The secret is only known right after it was made. */
const WebhookDetails: React.FC<{ path: string; secret: string; onClose: () => void }> = ({
  path,
  secret,
  onClose,
}) => (
  <Dialog open fullWidth maxWidth="sm">
    <DialogTitle>Add the webhook to your Git server</DialogTitle>
    <DialogContent>
      <Stack spacing={2} sx={{ pt: 1 }}>
        <Alert severity="warning">
          Copy the secret now: it can’t be shown again. Anyone with it can start this job.
        </Alert>
        <CopyField label="Address" value={webhookAddress(path)} />
        <CopyField label="Secret" value={secret} />
        <Typography variant="body2">
          <b>GitHub, Gitea and Forgejo:</b> Settings → Webhooks. Choose the content type{' '}
          <code>application/json</code>, enter the secret, and send push events.
        </Typography>
        <Typography variant="body2">
          <b>GitLab:</b> Settings → Webhooks. Enter the secret as the secret token, and choose push
          events or tag push events.
        </Typography>
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          The Git server must be able to reach this address.
        </Typography>
      </Stack>
    </DialogContent>
    <DialogActions>
      <Button variant="contained" onClick={onClose}>
        Done
      </Button>
    </DialogActions>
  </Dialog>
);

export default WebhookDetails;
