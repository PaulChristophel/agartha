import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useImport, type ImportResult } from 'src/hooks/transfer/useTransfer.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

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

const ImportDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const [file, setFile] = useState<{ name: string; content: string } | null>(null);
  const [update, setUpdate] = useState(false);
  const [unreadable, setUnreadable] = useState(false);
  const check = useImport();
  const store = useImport();
  const result = store.data ?? check.data;
  const stored = store.data?.stored ?? false;
  const error = store.error ?? check.error;

  const preview = (content: string, changes: boolean) => {
    store.reset();
    check.mutate({ content, update: changes, check: true });
  };
  const choose = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const chosen = event.target.files?.[0];
    if (!chosen) return;
    try {
      const content = await chosen.text();
      setUnreadable(false);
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
            aren’t shared with anyone at first.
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
            <Typography>The file is empty.</Typography>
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
              check.data.problems.length > 0 ||
              check.data.items.every(({ action }) => action === 'same' || action === 'keep')
            }
            onClick={() => file && store.mutate({ content: file.content, update, check: false })}
          >
            Import
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default ImportDialog;
