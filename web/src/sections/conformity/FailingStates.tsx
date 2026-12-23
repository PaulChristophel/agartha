import React, { useState } from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import Paper from '@mui/material/Paper';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { useFailingStates, type FailingState } from 'src/hooks/conformity/useFailingStates.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import FailingStateDialog from './FailingStateDialog.tsx';

/**
 * Shows which states fail on the most minions. It is loaded on demand, because the database reads
 * the highstates of all these minions for it.
 */
const FailingStates: React.FC = () => {
  const [open, setOpen] = useState(false);
  const [shown, setShown] = useState<FailingState | null>(null);
  const { data, error, isPending } = useFailingStates(open);
  return (
    <Box sx={{ mb: 2 }}>
      <Button size="small" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? 'Hide the most common failing states' : 'Show the most common failing states'}
      </Button>
      {open && isPending && <CircularProgress size={20} sx={{ ml: 1, verticalAlign: 'middle' }} />}
      {open && error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {open && data?.length === 0 && (
        <Typography variant="body2">No state failed on the minions that you can see.</Typography>
      )}
      {open && data && data.length > 0 && (
        <Paper variant="outlined" sx={{ mt: 1 }}>
          <TableContainer>
            <Table size="small" aria-label="Most common failing states">
              <TableHead>
                <TableRow>
                  <TableCell>State</TableCell>
                  <TableCell>ID</TableCell>
                  <TableCell>SLS</TableCell>
                  <TableCell align="right">Minions</TableCell>
                  <TableCell>Such as</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {data.map((row) => (
                  <TableRow key={`${row.state} ${row.sls} ${row.state_id}`}>
                    <TableCell>{row.state}</TableCell>
                    <TableCell sx={{ overflowWrap: 'anywhere' }}>{row.state_id}</TableCell>
                    <TableCell>{row.sls}</TableCell>
                    <TableCell align="right">
                      <Button
                        size="small"
                        aria-label={`Show the ${row.minions} minions where ${row.state_id} fails`}
                        onClick={() => setShown(row)}
                      >
                        {row.minions.toLocaleString()}
                      </Button>
                    </TableCell>
                    <TableCell>
                      {row.examples.map((id, index) => (
                        <React.Fragment key={id}>
                          {index > 0 && ', '}
                          <Link
                            component={RouterLink}
                            to={`/conformity/${encodeURIComponent(id)}?filter=failed`}
                          >
                            {id}
                          </Link>
                        </React.Fragment>
                      ))}
                      {row.minions > row.examples.length && ', …'}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
          <Typography variant="caption" sx={{ display: 'block', p: 1, color: 'text.secondary' }}>
            From the latest highstate of each minion that doesn’t conform. States that only failed
            because another one did are left out.
          </Typography>
        </Paper>
      )}
      {shown && <FailingStateDialog state={shown} onClose={() => setShown(null)} />}
    </Box>
  );
};

export default FailingStates;
