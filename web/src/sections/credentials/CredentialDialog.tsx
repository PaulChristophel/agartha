import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import ListSubheader from '@mui/material/ListSubheader';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';
import {
  KINDS,
  isSecretStore,
  useStoreHosts,
  useCredentials,
  type Credential,
  useSaveCredential,
  useCredentialTypes,
  type StoreSettings,
  type CredentialKind,
  type CredentialSecret,
} from 'src/hooks/credentials/useCredentials.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import StoreFields from './StoreFields.tsx';
import CustomFields from './CustomFields.tsx';
import { parsePillar } from '../run/command.ts';
import ReferenceFields from './ReferenceFields.tsx';
import SharingFields from '../teams/SharingFields.tsx';
import { partsOf, readReferences, referencesText } from './references.ts';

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
  const [settings, setSettings] = useState<StoreSettings>(
    credential?.settings ?? { address: '', namespace: '', auth: 'approle', role_id: '', mount: '' }
  );
  const [storeId, setStoreId] = useState(credential?.store_id ?? null);
  const [references, setReferences] = useState(credential?.references ?? {});
  const [variablesText, setVariablesText] = useState(
    credential?.kind === 'secret_variables' ? referencesText(credential.references) : ''
  );
  const [typeId, setTypeId] = useState<number | null>(credential?.type_id ?? null);
  const [inputs, setInputs] = useState<Record<string, string>>(credential?.inputs ?? {});
  const [fields, setFields] = useState<Record<string, string>>({});
  const { data: types = [] } = useCredentialTypes();
  const customType = kind === 'custom' ? types.find(({ id }) => id === typeId) : undefined;
  const { data: hosts = [] } = useStoreHosts();
  const { data: credentials = [] } = useCredentials();
  const stores = credentials.filter(isSecretStore);
  const save = useSaveCredential();

  // A new kind needs a new secret; otherwise an empty field keeps the stored one.
  const signsIn = isSecretStore({ kind });
  const linked = !signsIn && storeId !== null;
  const needsSecret =
    !editing ||
    kind !== credential.kind ||
    Boolean(credential.store_id) ||
    (signsIn && JSON.stringify(settings) !== JSON.stringify(credential.settings));
  const parsed = kind === 'secret_variables' && secretText ? readVariables(secretText) : null;
  const secretProblem = parsed?.error ?? '';
  const secretFields = customType?.fields.filter((field) => field.secret) ?? [];
  const customParts = secretFields.map(({ id, label }) => ({ part: id, label }));
  // Secret values of the same type stay when they are left empty.
  const keepsCustom =
    editing &&
    credential.kind === 'custom' &&
    credential.type_id === typeId &&
    !credential.store_id;
  const customReady =
    customType !== undefined &&
    customType.fields.every(
      (field) =>
        field.optional ||
        (field.secret
          ? linked
            ? Boolean(references[field.id]?.trim())
            : keepsCustom || Boolean(fields[field.id])
          : Boolean(inputs[field.id]?.trim()))
    );
  const chosen =
    kind === 'secret_variables'
      ? readReferences(variablesText)
      : {
          references: Object.fromEntries(
            (kind === 'custom' ? customParts : partsOf(kind))
              .map(({ part }) => [part, references[part]?.trim() ?? ''])
              .filter(([, reference]) => reference)
          ) as Record<string, string>,
          error: '',
        };
  const ready =
    name.trim() !== '' &&
    (kind === 'custom'
      ? customReady
      : linked
        ? !chosen.error && Object.keys(chosen.references).length > 0
        : secretText !== '' || (kind === 'device_login' && becomeText !== '') || !needsSecret) &&
    (linked || secretProblem === '') &&
    !save.isPending;
  const customInput = () =>
    kind === 'custom' && typeId !== null
      ? {
          type_id: typeId,
          inputs: Object.fromEntries(
            (customType?.fields ?? [])
              .filter((field) => !field.secret && inputs[field.id])
              .map(({ id }) => [id, inputs[id]])
          ),
        }
      : {};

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
        input: {
          name,
          kind,
          description,
          username,
          variable,
          ...sharing,
          ...customInput(),
          ...(linked
            ? { store_id: storeId, references: chosen.references }
            : kind === 'custom'
              ? {
                  secret: {
                    fields: Object.fromEntries(Object.entries(fields).filter(([, value]) => value)),
                  },
                }
              : { secret: secret(), settings: signsIn ? settings : undefined }),
        },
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
    hashicorp_vault: settings.auth === 'token' ? 'Token' : 'Secret ID',
    onepassword: 'Token',
    aws_secrets_manager: 'Secret access key',
    azure_key_vault: 'Client secret',
    custom: '',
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
              value={kind === 'custom' ? `custom:${typeId ?? ''}` : kind}
              onChange={(event) => {
                const [chosenKind, id] = event.target.value.split(':');
                setKind(chosenKind as CredentialKind);
                if (chosenKind === 'custom') setTypeId(Number(id));
              }}
            >
              {KINDS.filter(
                ([value]) =>
                  hosts.length > 0 || !isSecretStore({ kind: value }) || value === credential?.kind
              ).map(([value, label]) => (
                <MenuItem key={value} value={value}>
                  {label}
                </MenuItem>
              ))}
              {types.length > 0 && <ListSubheader>Defined by superusers</ListSubheader>}
              {types.map((type) => (
                <MenuItem key={type.id} value={`custom:${type.id}`}>
                  {type.name}
                </MenuItem>
              ))}
              {kind === 'custom' && !customType && (
                <MenuItem value={`custom:${typeId ?? ''}`}>
                  {credential?.type_name ?? 'Custom'}
                </MenuItem>
              )}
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
                  hashicorp_vault:
                    'Lets other credentials refer to key/value secrets in HashiCorp Vault. Use an AppRole or token that may only read what your playbooks need: whoever may use this credential can use all of that.',
                  onepassword:
                    'Lets other credentials refer to secrets in 1Password, with a service account or a Connect server. Give it only the vaults that your playbooks need: whoever may use this credential can use all of them.',
                  aws_secrets_manager:
                    'Lets other credentials refer to secrets in AWS Secrets Manager, with the access key of an IAM user. Give it only secretsmanager:GetSecretValue on the secrets that your playbooks need: whoever may use this credential can use all of them.',
                  azure_key_vault:
                    'Lets other credentials refer to secrets in one Azure key vault, as a service principal with a client secret. Give it only the role Key Vault Secrets User on that vault: whoever may use this credential can use all of its secrets.',
                  custom: customType?.description ?? '',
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
            {signsIn && (
              <StoreFields kind={kind} value={settings} hosts={hosts} onChange={setSettings} />
            )}
            {!signsIn && (stores.length > 0 || storeId !== null) && (
              <TextField
                select
                label="Secret"
                value={storeId ?? ''}
                onChange={(event) =>
                  setStoreId(event.target.value ? Number(event.target.value) : null)
                }
              >
                <MenuItem value="">Stored in Agartha</MenuItem>
                {stores.map((store) => (
                  <MenuItem key={store.id} value={store.id}>
                    From {store.name}
                  </MenuItem>
                ))}
                {storeId !== null && !stores.some(({ id }) => id === storeId) && (
                  <MenuItem value={storeId}>From a store of someone else</MenuItem>
                )}
              </TextField>
            )}
            {customType && (
              <CustomFields
                type={customType}
                inputs={inputs}
                fields={fields}
                linked={linked}
                keeps={keepsCustom}
                onInputs={setInputs}
                onFields={setFields}
              />
            )}
            {linked && (kind !== 'custom' || secretFields.length > 0) && (
              <ReferenceFields
                kind={kind}
                parts={kind === 'custom' ? customParts : undefined}
                store={stores.find(({ id }) => id === storeId)?.kind}
                references={references}
                text={variablesText}
                problem={variablesText ? chosen.error : ''}
                onReferences={setReferences}
                onText={setVariablesText}
              />
            )}
            {!linked && kind !== 'custom' && (
              <TextField
                required={needsSecret && kind !== 'device_login'}
                label={secretLabel}
                type={kind === 'secret_variables' || kind === 'ssh_key' ? 'text' : 'password'}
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
            )}
            {!linked && kind === 'device_login' && (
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
