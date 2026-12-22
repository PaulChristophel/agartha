import React from 'react';

import TextField from '@mui/material/TextField';
import Autocomplete from '@mui/material/Autocomplete';

import {
  isSecretStore,
  credentialKind,
  type Credential,
} from 'src/hooks/credentials/useCredentials.ts';

interface CredentialPickerProps {
  credentials: Credential[];
  value: number[];
  onChange: (ids: number[]) => void;
}

const describe = (credential: Credential) =>
  credential.variables.length > 0
    ? `${credentialKind(credential)}: ${credential.variables.join(', ')}`
    : credentialKind(credential);

/** Chooses the credentials that a playbook gets. IDs that the user can't see stay as they are. */
const CredentialPicker: React.FC<CredentialPickerProps> = ({ credentials, value, onChange }) => {
  const chosen = value.map(
    (id) =>
      credentials.find((credential) => credential.id === id) ??
      ({
        id,
        name: `Credential ${id}`,
        kind: 'secret_variables',
        variables: [],
      } as unknown as Credential)
  );
  return (
    <Autocomplete
      multiple
      options={credentials.filter((credential) => !isSecretStore(credential))}
      value={chosen}
      getOptionLabel={(credential) => credential.name}
      isOptionEqualToValue={(option, selected) => option.id === selected.id}
      groupBy={(credential) => credentialKind(credential)}
      onChange={(_, selected) => onChange(selected.map(({ id }) => id))}
      renderOption={({ key, ...props }, credential) => (
        <li key={key} {...props}>
          {credential.name}
          {credential.variables.length > 0 && ` (${credential.variables.join(', ')})`}
          {credential.shared && credential.owner && ` · ${credential.owner}`}
        </li>
      )}
      renderInput={(params) => (
        <TextField
          {...params}
          label="Credentials"
          helperText={
            chosen.length > 0
              ? chosen.map(describe).join(' · ')
              : 'Secrets from the Credentials page. Ansible gets them without Salt keeping them.'
          }
        />
      )}
    />
  );
};

export default CredentialPicker;
