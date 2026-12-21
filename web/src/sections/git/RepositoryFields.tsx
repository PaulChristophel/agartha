import React from 'react';

import Stack from '@mui/material/Stack';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';

import { isSSH } from './isSSH.ts';

/** Where a repository is, and how to sign in there. */
export interface RepositoryAddress {
  url: string;
  ref: string;
  credential_id: number | null;
}

interface RepositoryFieldsProps {
  value: RepositoryAddress;
  onChange: (next: Partial<RepositoryAddress>) => void;
  /** What to read in the repository. */
  children?: React.ReactNode;
}

/** Asks for the address of a Git repository. */
const RepositoryFields: React.FC<RepositoryFieldsProps> = ({ value, onChange, children }) => {
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const ssh = isSSH(value.url);
  const usable = credentials.filter(({ kind }) => kind === (ssh ? 'ssh_key' : 'git_token'));
  return (
    <>
      <TextField
        autoFocus
        required
        label="Address"
        placeholder="https://github.com/owner/repository"
        helperText="An HTTPS or SSH address, such as git@github.com:owner/repository.git."
        value={value.url}
        onChange={({ target: { value: url } }) =>
          // Tokens are for HTTPS and keys for SSH.
          onChange(isSSH(url) === ssh ? { url } : { url, credential_id: null })
        }
        slotProps={{ inputLabel: { shrink: true } }}
      />
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
        <TextField
          fullWidth
          label="Branch or tag"
          helperText="Empty for the default branch."
          value={value.ref}
          onChange={(event) => onChange({ ref: event.target.value })}
        />
        {children}
      </Stack>
      {enabled && (
        <TextField
          select
          label={ssh ? 'SSH key' : 'Access token'}
          helperText={
            ssh
              ? 'Add it on the Credentials page as an SSH private key, and its public key to the repository as a deploy key.'
              : 'Private repositories need one. Add it on the Credentials page as a Git access token.'
          }
          value={value.credential_id ?? ''}
          onChange={(event) =>
            onChange({ credential_id: event.target.value ? Number(event.target.value) : null })
          }
        >
          <MenuItem value="">None</MenuItem>
          {usable.map((credential) => (
            <MenuItem key={credential.id} value={credential.id}>
              {credential.name}
            </MenuItem>
          ))}
          {value.credential_id !== null && !usable.some(({ id }) => id === value.credential_id) && (
            <MenuItem value={value.credential_id}>A credential of someone else</MenuItem>
          )}
        </TextField>
      )}
    </>
  );
};

export default RepositoryFields;
