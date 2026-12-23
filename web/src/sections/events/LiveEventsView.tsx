import { Link } from 'react-router-dom';
import React, { memo, useState } from 'react';

import Box from '@mui/material/Box';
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
import PauseIcon from '@mui/icons-material/Pause';
import Typography from '@mui/material/Typography';
import PlayArrowIcon from '@mui/icons-material/PlayArrow';
import TableContainer from '@mui/material/TableContainer';

import useListFilters from 'src/hooks/useListFilters.ts';
import useLiveEvents, { MAX_EVENTS, type LiveEvent } from 'src/hooks/saltEvent/useLiveEvents.ts';

import Row from './Row.tsx';

// Most rows stay the same when others arrive.
const LiveRow = memo(Row);

/** What the page shows while it is paused. */
interface Pause {
  tag: string;
  masterID: string;
  events: LiveEvent[];
}

const LiveEventsView: React.FC = () => {
  const { get, typed, type, isFiltered, clear } = useListFilters(['tag', 'master_id']);
  const tag = get('tag');
  const masterID = get('master_id');
  const { events, isConnected, skipped } = useLiveEvents(tag, masterID);
  const [pause, setPause] = useState<Pause | null>(null);
  // Another filter shows other events, so that nothing is left to look at.
  const paused = pause?.tag === tag && pause.masterID === masterID ? pause : null;

  const shown = paused?.events ?? events;
  const held = new Set(paused?.events.map(({ id }) => id));
  const waiting = paused ? events.filter(({ id }) => !held.has(id)).length : 0;

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Live events
      </Typography>
      <Paper sx={{ p: 2, mb: 2, display: 'flex', flexWrap: 'wrap', gap: 2 }}>
        <TextField
          label="Tag"
          value={typed.tag}
          onChange={(event) => type('tag', event.target.value)}
          helperText="The start of the tag, such as salt/job"
          sx={{ flex: '1 1 260px' }}
        />
        <TextField
          label="Master ID"
          value={typed.master_id}
          onChange={(event) => type('master_id', event.target.value)}
          sx={{ flex: '1 1 260px' }}
        />
      </Paper>
      <Stack direction="row" sx={{ alignItems: 'center', flexWrap: 'wrap', gap: 1, mb: 1 }}>
        <Button
          variant="contained"
          size="small"
          startIcon={paused ? <PlayArrowIcon /> : <PauseIcon />}
          onClick={() => setPause(paused ? null : { tag, masterID, events })}
        >
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <Chip
          size="small"
          role="status"
          color={isConnected && !paused ? 'success' : 'default'}
          label={(!isConnected && 'Connecting…') || (paused && 'Paused') || 'Live'}
        />
        {waiting > 0 && (
          <Typography variant="body2">
            {waiting === MAX_EVENTS ? `${waiting} or more` : waiting} new
          </Typography>
        )}
        {isFiltered && (
          <Button size="small" onClick={clear}>
            Clear filters
          </Button>
        )}
        <Button size="small" component={Link} to="/events" sx={{ ml: 'auto' }}>
          Search all events
        </Button>
      </Stack>
      {skipped && (
        <Alert severity="info" sx={{ mb: 1 }}>
          Too many events arrived at once, so some are missing here. Search all events to see them.
        </Alert>
      )}
      <TableContainer component={Paper}>
        <Table size="small" aria-label="Live events">
          <TableHead>
            <TableRow>
              <TableCell />
              <TableCell>ID</TableCell>
              <TableCell>Tag</TableCell>
              <TableCell>Minion ID</TableCell>
              <TableCell>Master ID</TableCell>
              <TableCell>Received Time</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {shown.length === 0 && (
              <TableRow>
                <TableCell colSpan={6}>Waiting for new events…</TableCell>
              </TableRow>
            )}
            {shown.map((event) => (
              <LiveRow key={event.id} row={event} />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <Typography variant="caption" sx={{ display: 'block', mt: 1, color: 'text.secondary' }}>
        The newest {MAX_EVENTS} events since you opened this page.
      </Typography>
    </Box>
  );
};

export default LiveEventsView;
