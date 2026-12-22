import React from 'react';

import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';

import type { CredentialType } from 'src/hooks/credentials/useCredentials.ts';

import { injectsText } from './customTypes.ts';

interface CustomFieldsProps {
  type: CredentialType;
  inputs: Record<string, string>;
  fields: Record<string, string>;
  /** Whether the secret fields come from a secret store. */
  linked: boolean;
  /** Whether empty secret fields keep their stored values. */
  keeps: boolean;
  onInputs: (inputs: Record<string, string>) => void;
  onFields: (fields: Record<string, string>) => void;
}

const mono = { spellCheck: false, style: { fontFamily: 'monospace' } };

/** Asks for the values of a credential of a custom type. */
const CustomFields: React.FC<CustomFieldsProps> = ({
  type,
  inputs,
  fields,
  linked,
  keeps,
  onInputs,
  onFields,
}) => (
  <>
    <Typography variant="body2" sx={{ color: 'text.secondary' }}>
      {injectsText(type.injectors)}
    </Typography>
    {type.fields
      .filter((field) => !field.secret || !linked)
      .map((field) => (
        <TextField
          key={field.id}
          required={!field.optional && (!field.secret || !keeps)}
          label={field.label}
          type={field.secret && !field.multiline ? 'password' : 'text'}
          multiline={field.multiline}
          minRows={field.multiline ? 4 : undefined}
          autoComplete="off"
          value={(field.secret ? fields[field.id] : inputs[field.id]) ?? ''}
          helperText={
            [
              field.help,
              field.secret &&
                (keeps
                  ? 'Leave empty to keep the stored one, which can’t be shown.'
                  : 'Stored encrypted. It can’t be shown again.'),
            ]
              .filter(Boolean)
              .join(' ') || undefined
          }
          onChange={(event) =>
            field.secret
              ? onFields({ ...fields, [field.id]: event.target.value })
              : onInputs({ ...inputs, [field.id]: event.target.value })
          }
          slotProps={{ htmlInput: field.multiline ? mono : undefined }}
        />
      ))}
  </>
);

export default CustomFields;
