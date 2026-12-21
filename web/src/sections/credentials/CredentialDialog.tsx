import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';
import {
  KINDS,
  type Credential,
  useSaveCredential,
  type CredentialKind,
  type CredentialSecret,
} from 'src/hooks/credentials/useCredentials.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { parsePillar } from '../run/command.ts';
import SharingFields from '../teams/SharingFields.tsx';

interface CredentialDialogProps {
  credential?: Credential;
  onClose: () => void;
}

const mono = { style: { fontFamily: 'monospace' } };

/** Reads secret variables, written as YAML or JSON. */
function readVariables(text: string): { variables?: Record<string, unknown>; error: string } {
  try {
    const value: unknown = parsePillar(text);
    if (isDict(value) && Object.keys(value).length > 0) return { variables: value, error: '' };
    return { error: 'Write the variables as name: value, one per line.' };
  } catch (error) {
    return { error: errorMessage(error) };
  }
}

/** Creates or changes a credential. Stored secrets can be replaced, but never shown. */
const CredentialDialog: React.FC<CredentialDialogProps> = ({ credential, onClose }) => {
  const editing = credential !== undefined;
  const [name, setName] = useState(credential?.name ?? '');
  const [kind, setKind] = useState<CredentialKind>(credential?.kind ?? 'secret_variables');
  const [description, setDescription] = useState(credential?.description ?? '');
  const [username, setUsername] = useState(credential?.username ?? '');
  const [variable, setVariable] = useState(
    credential?.kind === 'git_token' ? (credential.variables[0] ?? 'git_token') : 'git_token'
  );
  const [sharing, setSharing] = useState<Sharing>({
    shared: credential?.shared ?? false,
    teams: credential?.teams ?? [],
  });
  const [secretText, setSecretText] = useState('');
  const save = useSaveCredential();

  // A new kind needs a new secret; otherwise an empty field keeps the stored one.
  const needsSecret = !editing || kind !== credential.kind;
  const parsed = kind === 'secret_variables' && secretText ? readVariables(secretText) : null;
  const secretProblem = parsed?.error ?? '';
  const ready =
    name.trim() !== '' &&
    (secretText !== '' || !needsSecret) &&
    secretProblem === '' &&
    !save.isPending;

  const secret = (): CredentialSecret | undefined => {
    if (!secretText) return undefined;
    switch (kind) {
      case 'secret_variables':
        return { variables: parsed?.variables };
      case 'vault_password':
        return { password: secretText };
      case 'ssh_key':
        return { private_key: secretText };
      default:
        return { token: secretText.trim() };
    }
  };

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    save.mutate(
      {
        id: credential?.id,
        input: { name, kind, description, username, variable, ...sharing, secret: secret() },
      },
      { onSuccess: onClose }
    );
  };

  const secretLabel = {
    secret_variables: 'Variables (YAML or JSON)',
    vault_password: 'Vault password',
    ssh_key: 'Private key',
    git_token: 'Token',
  }[kind];

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{editing ? `Change ${credential.name}` : 'New credential'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              required
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 100 } }}
            />
            <TextField
              select
              label="Kind"
              value={kind}
              onChange={(event) => setKind(event.target.value as CredentialKind)}
            >
              {KINDS.map(([value, label]) => (
                <MenuItem key={value} value={value}>
                  {label}
                </MenuItem>
              ))}
            </TextField>
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              {
                {
                  secret_variables:
                    'The variables reach the playbook like the others, but are never shown, stored in Salt’s jobs, or sent in notifications. They win over variables with the same name.',
                  vault_password:
                    'Lets the playbook use files encrypted with ansible-vault. A run can use one vault password.',
                  ssh_key:
                    'For Ansible’s SSH connections and for tasks such as git, which find its file in the variable agartha_ssh_key_file. Plays that connect through SSH can use remote_user: "{{ agartha_ssh_user }}". A run can use one key. Keys with a passphrase aren’t supported.',
                  git_token:
                    'Reaches the playbook as a variable, for tasks that fetch from your Git server.',
                }[kind]
              }
            </Typography>
            {(kind === 'ssh_key' || kind === 'git_token') && (
              <TextField
                label={kind === 'ssh_key' ? 'SSH user (optional)' : 'Git username (optional)'}
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                helperText={
                  kind === 'ssh_key'
                    ? 'Sets agartha_ssh_user.'
                    : username
                      ? `Also sets ${variable || 'git_token'}_username.`
                      : undefined
                }
              />
            )}
            {kind === 'git_token' && (
              <TextField
                required
                label="Variable"
                value={variable}
                onChange={(event) => setVariable(event.target.value.trim())}
                slotProps={{ htmlInput: { maxLength: 100, ...mono } }}
              />
            )}
            <TextField
              required={needsSecret}
              label={secretLabel}
              type={kind === 'vault_password' || kind === 'git_token' ? 'password' : 'text'}
              multiline={kind === 'secret_variables' || kind === 'ssh_key'}
              minRows={kind === 'ssh_key' ? 6 : 3}
              autoComplete="off"
              value={secretText}
              error={secretProblem !== ''}
              helperText={
                secretProblem ||
                (needsSecret
                  ? 'Stored encrypted. It can’t be shown again.'
                  : 'Leave empty to keep the stored one, which can’t be shown.')
              }
              onChange={(event) => setSecretText(event.target.value)}
              slotProps={{ htmlInput: { spellCheck: false, ...mono } }}
            />
            <TextField
              label="Description"
              multiline
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
            />
            <SharingFields
              useOnly
              value={sharing}
              label="Everyone can use it in their playbooks, without seeing it"
              onChange={setSharing}
            />
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={!ready}>
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default CredentialDialog;
