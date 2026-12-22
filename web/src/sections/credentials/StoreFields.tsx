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
  const aws = kind === 'aws_secrets_manager';
  const azure = kind === 'azure_key_vault';
  const field = (name: keyof StoreSettings) => ({
    value: value[name] ?? '',
    onChange: (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      onChange({ ...value, [name]: event.target.value }),
  });
  const address = {
    label: vault
      ? 'Address'
      : aws
        ? 'Endpoint (optional)'
        : azure
          ? 'Address of the vault'
          : 'Address of the Connect server',
    placeholder: vault
      ? 'https://vault.example.com:8200'
      : aws
        ? `https://secretsmanager.${value.region || 'eu-central-1'}.amazonaws.com`
        : azure
          ? 'https://team.vault.azure.net'
          : 'https://connect.example.com',
    hint: aws
      ? 'Empty for the endpoint of the region, which needs to be among the allowed hosts. '
      : azure
        ? 'Its sign-in host, such as login.microsoftonline.com, needs to be allowed too. '
        : vault
          ? ''
          : 'Leave empty for a service account. ',
  };
  return (
    <>
      {aws && (
        <>
          <TextField required label="Region" placeholder="eu-central-1" {...field('region')} />
          <TextField required label="Access key ID" {...field('access_key_id')} />
        </>
      )}
      <TextField
        required={vault || azure}
        label={address.label}
        placeholder={address.placeholder}
        helperText={`${address.hint}Allowed hosts: ${hosts.join(', ')}`}
        slotProps={{ inputLabel: { shrink: true } }}
        {...field('address')}
      />
      {azure && (
        <>
          <TextField required label="Tenant ID" {...field('tenant_id')} />
          <TextField required label="Client ID" {...field('client_id')} />
        </>
      )}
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
