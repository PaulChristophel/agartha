import React, { useState } from 'react';
import { Link } from 'react-router-dom';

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
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { usePlaybooks } from 'src/hooks/playbooks/usePlaybooks.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SharingChips from '../teams/SharingChips.tsx';
import TransferButtons from '../transfer/TransferButtons.tsx';

const PlaybooksView: React.FC = () => {
  const { data: playbooks = [], error, isPending } = usePlaybooks();
  const [search, setSearch] = useState('');

  const wanted = search.trim().toLowerCase();
  const rows = playbooks.filter(({ name, description, owner }) =>
    [name, description, owner].some((text) => text.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Ansible playbooks</Typography>
        <Stack direction="row" spacing={1}>
          <TransferButtons />
          <Button variant="contained" component={Link} to="/playbook/new">
            New playbook
          </Button>
        </Stack>
      </Stack>
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {playbooks.length > 0
            ? 'No playbooks match.'
            : 'No playbooks yet. Write, upload or import one to run it through Salt.'}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Playbooks">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Version</TableCell>
                <TableCell>Last changed</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((playbook) => (
                <TableRow key={playbook.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    <Link to={`/playbook/${playbook.id}`}>{playbook.name}</Link>
                    {playbook.source && (
                      <Chip
                        size="small"
                        variant="outlined"
                        color={playbook.source.error ? 'error' : 'default'}
                        label={playbook.source.error ? 'Git: failed' : 'Git'}
                        title={playbook.source.error || playbook.source.url}
                        sx={{ ml: 1 }}
                      />
                    )}
                    {playbook.description && (
                      <Typography
                        variant="body2"
                        sx={{ color: 'text.secondary', whiteSpace: 'pre-line' }}
                      >
                        {playbook.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>
                    {playbook.owner}
                    <SharingChips shared={playbook.shared} teams={playbook.teams} />
                  </TableCell>
                  <TableCell>{playbook.version}</TableCell>
                  <TableCell>{formatTime(playbook.updated_at)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </Stack>
  );
};

export default PlaybooksView;
