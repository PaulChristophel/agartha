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
  const [becomeText, setBecomeText] = useState('');
  const save = useSaveCredential();

  // A new kind needs a new secret; otherwise an empty field keeps the stored one.
  const needsSecret = !editing || kind !== credential.kind;
  const parsed = kind === 'secret_variables' && secretText ? readVariables(secretText) : null;
  const secretProblem = parsed?.error ?? '';
  const ready =
    name.trim() !== '' &&
    (secretText !== '' || (kind === 'device_login' && becomeText !== '') || !needsSecret) &&
    secretProblem === '' &&
    !save.isPending;

  const secret = (): CredentialSecret | undefined => {
    if (kind === 'device_login' && (secretText || becomeText)) {
      return { password: secretText, become_password: becomeText };
    }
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
    device_login: 'Password',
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
                    'For Ansible’s SSH connections and for tasks such as git, which find its file in the variable agartha_ssh_key_file. Plays that connect through SSH can use remote_user: "{{ agartha_ssh_user }}". A run can use one key, or up to five from a runner, which offers all of them to each device. Keys with a passphrase aren’t supported.',
                  device_login:
                    'Signs in to devices with a password, in runs from a runner. Without a password for sudo, the same one is used. Devices with a user of their own in the inventory keep it. For devices with an SSH key, add that as another credential and fill in only the sudo password here.',
                  git_token:
                    'Reaches the playbook as a variable, for tasks that fetch from your Git server.',
                }[kind]
              }
            </Typography>
            {(kind === 'ssh_key' || kind === 'git_token' || kind === 'device_login') && (
              <TextField
                label={
                  {
                    ssh_key: 'SSH user (optional)',
                    git_token: 'Git username (optional)',
                    device_login: 'User',
                  }[kind]
                }
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                helperText={
                  kind === 'ssh_key'
                    ? 'Sets agartha_ssh_user. Runs from a runner sign in as this user.'
                    : kind === 'git_token' && username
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
              required={needsSecret && kind !== 'device_login'}
              label={secretLabel}
              type={
                ['vault_password', 'git_token', 'device_login'].includes(kind) ? 'password' : 'text'
              }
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
            {kind === 'device_login' && (
              <TextField
                label="Password for sudo (if different)"
                type="password"
                autoComplete="off"
                value={becomeText}
                onChange={(event) => setBecomeText(event.target.value)}
                slotProps={{ htmlInput: mono }}
              />
            )}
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
