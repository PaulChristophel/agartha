import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import FormControlLabel from '@mui/material/FormControlLabel';
import CircularProgress from '@mui/material/CircularProgress';

import {
  credentialKind,
  useCredentials,
  type Credential,
  useDeleteCredential,
  useCredentialStatus,
} from 'src/hooks/credentials/useCredentials.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import SharingChips from '../teams/SharingChips.tsx';
import CredentialDialog from './CredentialDialog.tsx';

const CredentialsView: React.FC = () => {
  const superuser = useSession().authUser?.is_superuser ?? false;
  const [everyone, setEveryone] = useState(false);
  const { data: enabled } = useCredentialStatus();
  const { data: credentials = [], error, isPending } = useCredentials(superuser && everyone);
  const [editing, setEditing] = useState<Credential | 'new' | null>(null);
  const [deleting, setDeleting] = useState<Credential | null>(null);
  const remove = useDeleteCredential();
  const [search, setSearch] = useState('');
  const wanted = search.trim().toLowerCase();
  const rows = credentials.filter((credential) =>
    [
      credential.name,
      credential.description,
      credential.owner,
      credentialKind(credential),
      ...credential.variables,
    ].some((text) => text?.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Credentials</Typography>
        <Button variant="contained" disabled={!enabled} onClick={() => setEditing('new')}>
          New credential
        </Button>
      </Stack>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Secrets for playbooks: variables, Ansible Vault passwords, SSH keys and Git tokens. Agartha
        stores them encrypted and never shows them again. Runs hand them to Ansible through the Salt
        pillar, so they stay out of Salt’s jobs, returns and events, and are removed when the run
        ends. Credentials can also refer to secrets in HashiCorp Vault or 1Password, which Agartha
        then reads for each run.
      </Typography>
      {enabled === false && (
        <Alert severity="info">
          The credential store is off. To turn it on, set <code>credentials.key</code> in the
          configuration of Agartha, and add the agartha ext_pillar to the Salt master.
        </Alert>
      )}
      {superuser && (
        <FormControlLabel
          control={
            <Switch checked={everyone} onChange={(event) => setEveryone(event.target.checked)} />
          }
          label="Show the credentials of all users"
        />
      )}
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {credentials.length > 0 ? 'No credentials match.' : 'No credentials yet.'}
        </Typography>
      )}
      {isPending ? (
        <CircularProgress />
      ) : (
        rows.length > 0 && (
          <TableContainer component={Paper} variant="outlined">
            <Table size="small" aria-label="Credentials">
              <TableHead>
                <TableRow>
                  <TableCell>Name</TableCell>
                  <TableCell>Kind</TableCell>
                  <TableCell>Sets</TableCell>
                  <TableCell>Owner</TableCell>
                  <TableCell>Changed</TableCell>
                  <TableCell />
                </TableRow>
              </TableHead>
              <TableBody>
                {rows.map((credential) => (
                  <TableRow key={credential.id}>
                    <TableCell>
                      <Typography variant="body2">{credential.name}</Typography>
                      {credential.description && (
                        <Typography variant="caption" sx={{ color: 'text.secondary' }}>
                          {credential.description}
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell>
                      {credentialKind(credential)}
                      {credential.store_id && ' (from a secret store)'}
                    </TableCell>
                    <TableCell sx={{ fontFamily: 'monospace', overflowWrap: 'anywhere' }}>
                      {credential.settings?.address ||
                        credential.variables.join(', ') ||
                        (credential.username ? `user ${credential.username}` : '')}
                    </TableCell>
                    <TableCell>
                      {credential.owner}
                      <SharingChips shared={credential.shared} teams={credential.teams} />
                    </TableCell>
                    <TableCell>{formatTime(credential.updated_at)}</TableCell>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {credential.editable && (
                        <>
                          <Button
                            size="small"
                            disabled={!enabled}
                            onClick={() => setEditing(credential)}
                          >
                            Edit
                          </Button>
                          <Button
                            size="small"
                            color="error"
                            onClick={() => setDeleting(credential)}
                          >
                            Delete
                          </Button>
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        )
      )}
      {editing && (
        <CredentialDialog
          credential={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          action="Delete"
          color="error"
          disabled={remove.isPending}
          onClose={() => {
            remove.reset();
            setDeleting(null);
          }}
          onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          <Typography>
            Saved jobs and schedules that use it fail until they are changed. This can’t be undone.
          </Typography>
          {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default CredentialsView;
