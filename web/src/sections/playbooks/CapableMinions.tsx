import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { checkMinions } from './minions.ts';
import { installAnsible } from './installAnsible.ts';
import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';

/** Shows which of the targeted minions can run playbooks, and installs Ansible on them. */
const CapableMinions: React.FC<{ tgt: string; tgtType: string }> = ({ tgt, tgtType }) => {
  const [installing, setInstalling] = useState<string[] | null>(null);
  const check = useMutation({ mutationFn: () => checkMinions(tgt, tgtType) });
  const install = useMutation({
    mutationFn: async (minions: string[]) => ({
      jid: await installAnsible(minions),
      submittedAt: Date.now(),
    }),
  });

  return (
    <Stack spacing={1}>
      <Button
        disabled={!tgt || check.isPending}
        onClick={() => check.mutate()}
        sx={{ alignSelf: 'flex-start' }}
      >
        Find capable minions
      </Button>
      {check.isPending && <LinearProgress aria-label="Asking the minions" />}
      {check.error && <Alert severity="error">{errorMessage(check.error)}</Alert>}
      {check.data && (
        <Alert severity={check.data.able.length > 0 ? 'info' : 'warning'}>
          <div>Can run playbooks: {check.data.able.join(', ') || 'none'}</div>
          {check.data.unable.length > 0 && (
            <div>Can’t: {check.data.unable.join(', ')}. They need Ansible and a UTF-8 locale.</div>
          )}
          {check.data.silent.length > 0 && <div>Didn’t answer: {check.data.silent.join(', ')}</div>}
          {check.data.unable.length > 0 && (
            <Button
              size="small"
              disabled={install.isPending}
              onClick={() => setInstalling(check.data.unable)}
            >
              Install Ansible where it’s missing
            </Button>
          )}
          {check.data.able.length > 0 && (
            <Button
              size="small"
              disabled={install.isPending}
              onClick={() => setInstalling(check.data.able)}
            >
              Update Ansible
            </Button>
          )}
        </Alert>
      )}
      {install.isPending && <LinearProgress aria-label="Starting the installation" />}
      {install.error && <Alert severity="error">{errorMessage(install.error)}</Alert>}
      {install.data && (
        <>
          <Typography variant="h6">Ansible installation</Typography>
          <Typography variant="body2">
            This can take several minutes. The minion may restart 10 seconds after it returns. Then
            find capable minions again.
          </Typography>
          <JobDetailsPanel
            key={install.data.jid}
            jid={install.data.jid}
            submittedAt={install.data.submittedAt}
          />
        </>
      )}
      {installing && (
        <ConfirmDialog
          title={`Install or update Ansible on ${installing.length} ${installing.length === 1 ? 'minion' : 'minions'}?`}
          action="Install"
          onClose={() => setInstalling(null)}
          onConfirm={() => {
            install.mutate(installing);
            setInstalling(null);
          }}
        >
          <Typography sx={{ overflowWrap: 'anywhere' }}>{installing.join(', ')}</Typography>
          <Typography variant="body2" sx={{ mt: 2, color: 'text.secondary' }}>
            Salt’s own pip installs the latest version from the package index in Agartha’s settings.
            If none is set, it uses the one set on the minion, or PyPI. It takes about 600 MB of
            disk space on each minion.
          </Typography>
          <Typography variant="body2" sx={{ mt: 2, color: 'text.secondary' }}>
            A systemd drop-in then adds Ansible to the path of the salt-minion service. The service
            restarts once for that, which stops other jobs that are running on the minion.
          </Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default CapableMinions;
