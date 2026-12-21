import React from 'react';

import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import type { StoreSettings, CredentialKind } from 'src/hooks/credentials/useCredentials.ts';

interface StoreFieldsProps {
  kind: CredentialKind;
  value: StoreSettings;
  /** The hosts that the configuration allows. */
  hosts: string[];
  onChange: (value: StoreSettings) => void;
}

/** Asks how to reach a secret store. */
const StoreFields: React.FC<StoreFieldsProps> = ({ kind, value, hosts, onChange }) => {
  const vault = kind === 'hashicorp_vault';
  const field = (name: keyof StoreSettings) => ({
    value: value[name],
    onChange: (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      onChange({ ...value, [name]: event.target.value }),
  });
  return (
    <>
      <TextField
        required={vault}
        label={vault ? 'Address' : 'Address of the Connect server'}
        placeholder={vault ? 'https://vault.example.com:8200' : 'https://connect.example.com'}
        helperText={`${vault ? '' : 'Leave empty for a service account. '}Allowed hosts: ${hosts.join(', ')}`}
        slotProps={{ inputLabel: { shrink: true } }}
        {...field('address')}
      />
      {vault && (
        <>
          <TextField select label="Sign in with" {...field('auth')}>
            <MenuItem value="approle">AppRole</MenuItem>
            <MenuItem value="token">Token</MenuItem>
          </TextField>
          {value.auth === 'approle' && (
            <>
              <TextField required label="Role ID" {...field('role_id')} />
              <TextField
                label="Mount path of the AppRole"
                helperText="Empty for approle."
                {...field('mount')}
              />
            </>
          )}
          <TextField
            label="Namespace"
            helperText="Only for HashiCorp Vault Enterprise."
            {...field('namespace')}
          />
        </>
      )}
    </>
  );
};

export default StoreFields;
