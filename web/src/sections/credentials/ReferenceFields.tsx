import React from 'react';

import TextField from '@mui/material/TextField';

import type { CredentialKind } from 'src/hooks/credentials/useCredentials.ts';

import { partsOf } from './references.ts';

interface ReferenceFieldsProps {
  kind: CredentialKind;
  /** The kind of the secret store, if the user can see it. */
  store?: CredentialKind;
  references: Record<string, string>;
  /** The references of secret variables, as the user writes them. */
  text: string;
  problem: string;
  /** The parts of a custom credential, instead of those of the kind. */
  parts?: { part: string; label: string }[];
  onReferences: (references: Record<string, string>) => void;
  onText: (text: string) => void;
}

const mono = { spellCheck: false, style: { fontFamily: 'monospace' } };

/** Asks where a credential finds its secret in a store. */
const ReferenceFields: React.FC<ReferenceFieldsProps> = ({
  kind,
  store,
  references,
  text,
  problem,
  parts: custom,
  onReferences,
  onText,
}) => {
  const examples: Partial<Record<CredentialKind, string>> = {
    onepassword: 'op://vault/item/field',
    aws_secrets_manager: 'web/db#password',
    azure_key_vault: 'web-db',
  };
  const example = (store && examples[store]) ?? 'secret/web/db#password';
  if (kind === 'secret_variables') {
    return (
      <TextField
        required
        multiline
        minRows={3}
        label="Variables and where they are"
        placeholder={`db_password: ${example}`}
        value={text}
        error={problem !== ''}
        helperText={problem || `One per line, such as db_password: ${example}`}
        onChange={(event) => onText(event.target.value)}
        slotProps={{ htmlInput: mono, inputLabel: { shrink: true } }}
      />
    );
  }
  const parts = custom ?? partsOf(kind);
  return parts.map(({ part, label }) => (
    <TextField
      key={part}
      required={parts.length === 1}
      label={label}
      placeholder={example}
      value={references[part] ?? ''}
      helperText={`Where it is, such as ${example}`}
      onChange={(event) => onReferences({ ...references, [part]: event.target.value })}
      slotProps={{ htmlInput: mono, inputLabel: { shrink: true } }}
    />
  ));
};

export default ReferenceFields;
