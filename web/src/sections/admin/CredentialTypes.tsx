import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  useCredentialTypes,
  type CredentialType,
  type CredentialField,
  useSaveCredentialType,
  useDeleteCredentialType,
} from 'src/hooks/credentials/useCredentials.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import {
  newField,
  injectsText,
  readInjectors,
  injectorsText,
  EXAMPLE_INJECTORS,
} from '../credentials/customTypes.ts';

const mono = { spellCheck: false, style: { fontFamily: 'monospace' } };

const FLAGS = [
  ['secret', 'Secret'],
  ['multiline', 'Several lines'],
  ['optional', 'Optional'],
] as const;

/** Defines or changes a credential type. */
const TypeDialog: React.FC<{ type?: CredentialType; onClose: () => void }> = ({
  type,
  onClose,
}) => {
  const [name, setName] = useState(type?.name ?? '');
  const [description, setDescription] = useState(type?.description ?? '');
  const [fields, setFields] = useState<CredentialField[]>(
    type?.fields ?? [{ ...newField(), id: 'token', label: 'Token' }]
  );
  const [text, setText] = useState(type ? injectorsText(type.injectors) : EXAMPLE_INJECTORS);
  const save = useSaveCredentialType();
  const read = readInjectors(text);
  const change = (index: number, part: Partial<CredentialField>) =>
    setFields(fields.map((field, at) => (at === index ? { ...field, ...part } : field)));

  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (!read.injectors) return;
          save.mutate(
            { id: type?.id, input: { name, description, fields, injectors: read.injectors } },
            { onSuccess: onClose }
          );
        }}
      >
        <DialogTitle>{type ? `Change ${type.name}` : 'New credential type'}</DialogTitle>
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
              multiline
              label="Description"
              helperText="Shown to those who create a credential of this type"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
            />
            <Typography variant="h6">Fields</Typography>
            {fields.map((field, index) => (
              <Stack key={index} spacing={1} component={Paper} variant="outlined" sx={{ p: 1.5 }}>
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                  <TextField
                    required
                    size="small"
                    label="ID"
                    value={field.id}
                    onChange={(event) => change(index, { id: event.target.value.trim() })}
                    slotProps={{ htmlInput: { maxLength: 50, ...mono } }}
                  />
                  <TextField
                    required
                    size="small"
                    label="Label"
                    value={field.label}
                    onChange={(event) => change(index, { label: event.target.value })}
                    slotProps={{ htmlInput: { maxLength: 100 } }}
                  />
                  <TextField
                    size="small"
                    label="Help"
                    sx={{ flexGrow: 1 }}
                    value={field.help}
                    onChange={(event) => change(index, { help: event.target.value })}
                    slotProps={{ htmlInput: { maxLength: 500 } }}
                  />
                </Stack>
                <Stack direction="row" spacing={1} sx={{ alignItems: 'center', flexWrap: 'wrap' }}>
                  {FLAGS.map(([flag, label]) => (
                    <FormControlLabel
                      key={flag}
                      label={label}
                      control={
                        <Checkbox
                          checked={field[flag]}
                          onChange={(event) => change(index, { [flag]: event.target.checked })}
                        />
                      }
                    />
                  ))}
                  <Button
                    color="error"
                    disabled={fields.length === 1}
                    onClick={() => setFields(fields.filter((_, at) => at !== index))}
                  >
                    Remove field {field.id}
                  </Button>
                </Stack>
              </Stack>
            ))}
            <Button
              sx={{ alignSelf: 'flex-start' }}
              disabled={fields.length >= 20}
              onClick={() => setFields([...fields, newField()])}
            >
              Add field
            </Button>
            <TextField
              required
              multiline
              minRows={6}
              label="Where the values go (YAML)"
              value={text}
              error={read.error !== ''}
              helperText={
                read.error ||
                'variables of the playbook, environment variables of ansible-playbook, and files whose paths go in the variables named. {{ id }} stands for a field.'
              }
              onChange={(event) => setText(event.target.value)}
              slotProps={{ htmlInput: mono }}
            />
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={!name.trim() || !read.injectors || save.isPending}
          >
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

/** Lets superusers define kinds of credentials. */
const CredentialTypes: React.FC = () => {
  const { data: types = [], error, isPending } = useCredentialTypes();
  const remove = useDeleteCredentialType();
  const [editing, setEditing] = useState<CredentialType | 'new' | null>(null);
  const [deleting, setDeleting] = useState<CredentialType | null>(null);

  if (isPending) return <CircularProgress />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      <Stack direction="row" spacing={2} sx={{ alignItems: 'center' }}>
        <Typography variant="body2" sx={{ color: 'text.secondary', flexGrow: 1 }}>
          Kinds of credentials for services that the built-in kinds don’t cover. Everyone can create
          credentials of these types, on the Credentials page.{' '}
          <HelpLink to="credentials#define-your-own-kinds">How types work</HelpLink>
        </Typography>
        <Button variant="contained" sx={{ flexShrink: 0 }} onClick={() => setEditing('new')}>
          New type
        </Button>
      </Stack>
      {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
      {types.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Credential types">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Fields</TableCell>
                <TableCell>Sets</TableCell>
                <TableCell>Credentials</TableCell>
                <TableCell />
              </TableRow>
            </TableHead>
            <TableBody>
              {types.map((type) => (
                <TableRow key={type.id}>
                  <TableCell>
                    {type.name}
                    {type.description && (
                      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                        {type.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>{type.fields.map(({ label }) => label).join(', ')}</TableCell>
                  <TableCell>{injectsText(type.injectors)}</TableCell>
                  <TableCell>{type.credentials}</TableCell>
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>
                    <Button size="small" onClick={() => setEditing(type)}>
                      Change
                    </Button>
                    <Button
                      size="small"
                      color="error"
                      disabled={type.credentials > 0}
                      onClick={() => setDeleting(type)}
                    >
                      Delete
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {editing && (
        <TypeDialog
          type={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          action="Delete"
          color="error"
          onClose={() => setDeleting(null)}
          onConfirm={() => {
            remove.mutate(deleting.id);
            setDeleting(null);
          }}
        >
          Nobody can create credentials of this type any more.
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default CredentialTypes;
