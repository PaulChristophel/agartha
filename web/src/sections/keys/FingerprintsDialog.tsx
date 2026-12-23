import React from 'react';
import { useQuery } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { executeWheel } from 'src/api/salt.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { KeyRow } from './KeysTable.tsx';
import type { KeyState } from './keyStates.ts';

/** How Salt names the states of keys. */
const SALT_STATES: Record<KeyState, string> = {
  accepted: 'minions',
  denied: 'minions_denied',
  pending: 'minions_pre',
  rejected: 'minions_rejected',
};

/** Fingerprints by state and minion. A minion can have several denied keys. */
type Fingerprints = Partial<Record<string, Record<string, string | string[]>>>;

interface FingerprintsDialogProps {
  rows: KeyRow[];
  onClose: () => void;
}

/** Shows the fingerprints of keys, to compare with those on the minions before accepting them. */
const FingerprintsDialog: React.FC<FingerprintsDialogProps> = ({ rows, onClose }) => {
  const names = [...new Set(rows.map((row) => row.name))];
  const { data, isPending, error } = useQuery({
    queryKey: queryKeys.saltKeys.fingerprints(names),
    queryFn: ({ signal }) =>
      executeWheel<{ fun: string; match: string[] }, Fingerprints>(
        { fun: 'key.finger', match: names },
        signal
      ),
    // A minion can get a new key at any time, and an old fingerprint would then mislead.
    staleTime: 0,
    gcTime: 0,
  });

  const fingerprintOf = ({ name, state }: KeyRow) => {
    const found = data?.[SALT_STATES[state]]?.[name];
    return found === undefined ? 'Not found' : [found].flat().join('\n');
  };

  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <DialogTitle>Fingerprints</DialogTitle>
      <DialogContent>
        <Typography gutterBottom>
          To check that a key belongs to its minion, run <code>salt-call --local key.finger</code>{' '}
          on the minion and compare.
        </Typography>
        {error ? (
          <Alert severity="error">Couldn’t load the fingerprints: {errorMessage(error)}</Alert>
        ) : isPending ? (
          <CircularProgress size={24} aria-label="Loading fingerprints" />
        ) : (
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Minion ID</TableCell>
                <TableCell>State</TableCell>
                <TableCell>Fingerprint</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((row) => (
                <TableRow key={row.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>{row.name}</TableCell>
                  <TableCell>{row.state}</TableCell>
                  <TableCell
                    sx={{
                      fontFamily: 'monospace',
                      whiteSpace: 'pre-wrap',
                      overflowWrap: 'anywhere',
                    }}
                  >
                    {fingerprintOf(row)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default FingerprintsDialog;
