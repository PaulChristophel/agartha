import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';
import { VERSIONS, installEnvironment } from './environments.ts';

/** Adds another version of Ansible to a runner, next to the ones that it has. */
const InstallEnvironment: React.FC<{ runner: string }> = ({ runner }) => {
  const [version, setVersion] = useState('');
  const [confirming, setConfirming] = useState(false);
  const install = useMutation({
    mutationFn: async () => ({
      jid: await installEnvironment(runner, version),
      submittedAt: Date.now(),
    }),
  });
  return (
    <Stack spacing={1}>
      <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
        <TextField
          select
          size="small"
          label="Another Ansible version"
          value={version}
          onChange={(event) => setVersion(event.target.value)}
          sx={{ minWidth: 220 }}
        >
          {VERSIONS.map((name) => (
            <MenuItem key={name} value={name}>
              ansible-core {name}
            </MenuItem>
          ))}
        </TextField>
        <Button disabled={!version || install.isPending} onClick={() => setConfirming(true)}>
          Install on the runner
        </Button>
        <HelpLink to="devices#use-several-versions-of-ansible">When to use this</HelpLink>
      </Stack>
      {install.error && <Alert severity="error">{errorMessage(install.error)}</Alert>}
      {install.data && (
        <>
          <Typography variant="body2">
            This can take several minutes. Then enter the version as the Ansible environment of
            playbook runs.
          </Typography>
          <JobDetailsPanel
            key={install.data.jid}
            jid={install.data.jid}
            submittedAt={install.data.submittedAt}
          />
        </>
      )}
      {confirming && (
        <ConfirmDialog
          title={`Install ansible-core ${version} on ${runner}?`}
          action="Install"
          onClose={() => setConfirming(false)}
          onConfirm={() => {
            setConfirming(false);
            install.mutate();
          }}
        >
          <Typography variant="body2">
            It goes to /opt/agartha/ansible/{version} and takes about 600 MB. The Ansible that the
            runner has stays the default. If the version is there already, this updates it.
          </Typography>
          <Typography variant="body2" sx={{ mt: 2, color: 'text.secondary' }}>
            The runner needs a Python that this version supports, such as Python 3.12 for
            ansible-core 2.16. The packages come from the package index in Agartha’s settings. If
            none is set, pip on the runner decides.
          </Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default InstallEnvironment;
