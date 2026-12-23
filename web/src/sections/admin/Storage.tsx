import React from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { useStorage } from 'src/hooks/admin/useAdmin.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';
import formatMegabytes from 'src/utils/formatMegabytes.ts';

/** Shows how much Salt stored, to decide whether old data should go. */
const Storage: React.FC = () => {
  const { data: tables, error, isPending } = useStorage();
  return (
    <Paper sx={{ p: 2 }}>
      <Typography variant="h6">Stored data</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary', mb: 1 }}>
        What Salt stored in the database. If the oldest rows are always about as old, something
        deletes them already, such as keep_jobs_seconds of Salt. To let Agartha delete old rows, set
        cleanup.jobs_days and cleanup.events_days under Settings. The database reuses the space that
        this frees, but the sizes here hardly shrink.
      </Typography>
      {isPending && <CircularProgress size={24} />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {tables && (
        <TableContainer>
          <Table size="small" aria-label="Stored data">
            <TableHead>
              <TableRow>
                <TableCell>Table</TableCell>
                <TableCell align="right">Size</TableCell>
                <TableCell align="right">Rows, about</TableCell>
                <TableCell>Oldest row</TableCell>
                <TableCell>Agartha deletes</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {tables.map((table) => (
                <TableRow key={table.name}>
                  <TableCell sx={{ fontFamily: 'monospace' }}>{table.name}</TableCell>
                  <TableCell align="right">{formatMegabytes(table.bytes / 1024 ** 2)}</TableCell>
                  <TableCell align="right">{table.rows?.toLocaleString() ?? 'Unknown'}</TableCell>
                  <TableCell>{table.oldest ? formatTime(table.oldest) : 'None'}</TableCell>
                  <TableCell>
                    {table.keep_days > 0 ? `After ${table.keep_days} days` : 'Nothing'}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </Paper>
  );
};

export default Storage;
