import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TableRow from '@mui/material/TableRow';
import TextField from '@mui/material/TextField';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import AlertTitle from '@mui/material/AlertTitle';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useImport, type TowerNote, type ImportResult } from 'src/hooks/transfer/useTransfer.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';

type Item = ImportResult['items'][number];

const KINDS: Record<Item['kind'], string> = {
  inventory: 'Inventory',
  playbook: 'Playbook',
  saved_job: 'Saved job',
};
const PLANS: Record<Item['action'], string> = {
  create: 'Will be added',
  update: 'Will be changed',
  same: 'Is the same already',
  keep: 'Differs, stays as it is',
};
const RESULTS: Record<Item['action'], string> = {
  ...PLANS,
  create: 'Added',
  update: 'Changed',
  keep: 'Differs, stayed as it was',
};

const Notes: React.FC<{ title: string; severity: 'warning' | 'info'; notes: TowerNote[] }> = ({
  title,
  severity,
  notes,
}) =>
  notes.length > 0 && (
    <Alert severity={severity} slotProps={{ message: { sx: { minWidth: 0 } } }}>
      <AlertTitle>{title}</AlertTitle>
      <Stack spacing={1} sx={{ maxHeight: 300, overflow: 'auto', overflowWrap: 'anywhere' }}>
        {notes.map(({ text, names }) => (
          <div key={text}>
            {text}
            <Typography variant="caption" component="div" sx={{ color: 'text.secondary' }}>
              {names.join(', ')}
            </Typography>
          </div>
        ))}
      </Stack>
    </Alert>
  );

const ImportDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const [file, setFile] = useState<{ name: string; content: string } | null>(null);
  const [update, setUpdate] = useState(false);
  const [unreadable, setUnreadable] = useState(false);
  const [runner, setRunner] = useState('');
  const check = useImport();
  const store = useImport();
  const result = store.data ?? check.data;
  const stored = store.data?.stored ?? false;
  const error = store.error ?? check.error;
  // It stays known while another check runs.
  const [tower, setTower] = useState(false);

  const preview = (content: string, changes: boolean) => {
    store.reset();
    check.mutate(
      { content, update: changes, check: true, runner: runner.trim() },
      { onSuccess: (found) => setTower(found.tower ?? false) }
    );
  };
  const choose = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const chosen = event.target.files?.[0];
    if (!chosen) return;
    try {
      const content = await chosen.text();
      setUnreadable(false);
      setTower(false);
      setFile({ name: chosen.name, content });
      preview(content, update);
    } catch {
      setUnreadable(true);
    }
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Import file</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Typography>
            Adds the saved jobs, playbooks and inventories of an export. They will belong to you and
            aren’t shared with anyone at first. This also reads what <code>awx export</code> writes
            for Ansible Tower and AWX.{' '}
            <HelpLink to="from-tower#import-from-tower">How that works</HelpLink>
          </Typography>
          {!stored && (
            <>
              <Button component="label" variant="outlined" sx={{ alignSelf: 'flex-start' }}>
                {file ? file.name : 'Choose a file…'}
                <input
                  hidden
                  type="file"
                  accept=".yaml,.yml,.json"
                  aria-label="File"
                  onChange={(event) => void choose(event)}
                />
              </Button>
              <FormControlLabel
                control={
                  <Checkbox
                    checked={update}
                    onChange={(event) => {
                      setUpdate(event.target.checked);
                      if (file) preview(file.content, event.target.checked);
                    }}
                  />
                }
                label="Change what I already have under the same names"
              />
            </>
          )}
          {tower && !stored && (
            <TextField
              required
              label="Runner"
              value={runner}
              onChange={(event) => setRunner(event.target.value)}
              helperText="The ID of the minion that has Ansible and reaches the hosts. All imported inventories become device lists with this runner, which you can change later. Lists that you already have keep theirs."
            />
          )}
          {update && !stored && (
            <Alert severity="info">
              Schedules and webhooks use the changed jobs from their next run on.
            </Alert>
          )}
          {(check.isPending || store.isPending) && <CircularProgress color="success" />}
          {unreadable && <Alert severity="error">The file can’t be read.</Alert>}
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
          {result && result.problems.length > 0 && (
            <Alert severity="error">
              Nothing can be imported until this is solved:
              {result.problems.map((problem) => (
                <div key={problem}>{problem}</div>
              ))}
            </Alert>
          )}
          {result && result.problems.length === 0 && result.items.length === 0 && (
            <Typography>
              {result.left?.length ? 'Nothing can be imported yet.' : 'The file is empty.'}
            </Typography>
          )}
          {result && (
            <Notes
              severity="warning"
              title={stored ? 'Left out' : 'Will be left out'}
              notes={result.left ?? []}
            />
          )}
          {result && result.problems.length === 0 && result.items.length > 0 && (
            <Table size="small" aria-label="Contents">
              <TableHead>
                <TableRow>
                  <TableCell>Kind</TableCell>
                  <TableCell>Name</TableCell>
                  <TableCell>{stored ? 'Result' : 'Plan'}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {result.items.map(({ kind, name, action }) => (
                  <TableRow key={`${kind} ${name}`}>
                    <TableCell>{KINDS[kind]}</TableCell>
                    <TableCell sx={{ overflowWrap: 'anywhere' }}>{name}</TableCell>
                    <TableCell>{(stored ? RESULTS : PLANS)[action]}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {result && (
            <Notes severity="info" title="What to know and do" notes={result.notes ?? []} />
          )}
          {(result?.left?.length ?? 0) > 0 && (
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              Once you have added what is missing, import the same file again. What is here already
              stays as it is.
            </Typography>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{stored ? 'Close' : 'Cancel'}</Button>
        {!stored && (
          <Button
            variant="contained"
            disabled={
              !file ||
              check.isPending ||
              store.isPending ||
              !check.data ||
              (tower && !runner.trim()) ||
              check.data.problems.length > 0 ||
              check.data.items.every(({ action }) => action === 'same' || action === 'keep')
            }
            onClick={() =>
              file &&
              store.mutate({ content: file.content, update, check: false, runner: runner.trim() })
            }
          >
            Import
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default ImportDialog;
