import React, { useState } from 'react';

import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { useFreezes, type Freeze, useDeleteFreeze } from 'src/hooks/freezes/useFreezes.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import FreezeDialog from './FreezeDialog.tsx';
import { describeTiming } from '../schedules/timing.ts';

const describeWhen = (freeze: Freeze) =>
  freeze.cron
    ? `${describeTiming(freeze.cron, null, freeze.time_zone)}, for ${+(freeze.duration / 60).toFixed(2)} hours (${freeze.time_zone})`
    : `${formatTime(freeze.starts_at ?? undefined)} to ${formatTime(freeze.ends_at ?? undefined)}`;

const Standing: React.FC<{ freeze: Freeze }> = ({ freeze }) => {
  if (!freeze.enabled) return <Chip size="small" label="Off" />;
  if (freeze.active) return <Chip size="small" color="warning" label="On now" />;
  return freeze.next_start ? (
    <>Next {formatTime(freeze.next_start)}</>
  ) : (
    <Chip size="small" label="Over" />
  );
};

/** Lets superusers plan when Agartha starts nothing on its own. */
const Freezes: React.FC = () => {
  const { data: freezes = [], error, isPending } = useFreezes();
  const remove = useDeleteFreeze();
  const [editing, setEditing] = useState<Freeze | 'new' | null>(null);
  const [deleting, setDeleting] = useState<Freeze | null>(null);

  if (isPending) return <CircularProgress />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      <Stack direction="row" spacing={2} sx={{ alignItems: 'center' }}>
        <Typography variant="body2" sx={{ color: 'text.secondary', flexGrow: 1 }}>
          While a change freeze is on, schedules, webhooks, API tokens and the steps of rollouts
          start nothing. For maintenance windows, freeze the time between them.{' '}
          <HelpLink to="scheduling#change-freezes">How freezes work</HelpLink>
        </Typography>
        <Button variant="contained" sx={{ flexShrink: 0 }} onClick={() => setEditing('new')}>
          New freeze
        </Button>
      </Stack>
      {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
      {freezes.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Change freezes">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>When</TableCell>
                <TableCell>State</TableCell>
                <TableCell>Runs</TableCell>
                <TableCell>Exempt jobs</TableCell>
                <TableCell />
              </TableRow>
            </TableHead>
            <TableBody>
              {freezes.map((freeze) => (
                <TableRow key={freeze.id}>
                  <TableCell>
                    {freeze.name}
                    {freeze.reason && (
                      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                        {freeze.reason}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>{describeWhen(freeze)}</TableCell>
                  <TableCell>
                    <Standing freeze={freeze} />
                  </TableCell>
                  <TableCell>{freeze.skip ? 'Don’t start' : 'Wait'}</TableCell>
                  <TableCell>{freeze.exempt_jobs.length || ''}</TableCell>
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>
                    <Button size="small" onClick={() => setEditing(freeze)}>
                      Change
                    </Button>
                    <Button size="small" color="error" onClick={() => setDeleting(freeze)}>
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
        <FreezeDialog
          freeze={editing === 'new' ? undefined : editing}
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
          {deleting.active
            ? 'The freeze is on. Runs that wait for its end start within seconds.'
            : 'It doesn’t hold back any runs at the moment.'}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default Freezes;
