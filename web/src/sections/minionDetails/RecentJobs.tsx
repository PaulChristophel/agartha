import React from 'react';
import { Link } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import useReturnPaginated from 'src/hooks/saltReturn/useReturnPaginated.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';
import { functionLabel } from 'src/utils/saltFunctions.ts';

const SHOWN = 5;

/** The last jobs that a minion answered. Without a start, the API only looks at the last 7 days. */
const RecentJobs: React.FC<{ minion: string }> = ({ minion }) => {
  const { returns, isLoading, error } = useReturnPaginated(
    { minion, order_by: 'alter_time desc' },
    1,
    SHOWN
  );

  const content = () => {
    if (isLoading) return <CircularProgress size={20} />;
    if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
    if (returns.length === 0) {
      return (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          No jobs in the last 7 days.
        </Typography>
      );
    }
    return (
      <TableContainer>
        <Table size="small" aria-label="Recent jobs">
          <TableHead>
            <TableRow>
              <TableCell>Function</TableCell>
              <TableCell>Result</TableCell>
              <TableCell>Time</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {returns.map(({ jid, id, fun, success, alter_time }) => (
              <TableRow key={jid}>
                <TableCell sx={{ overflowWrap: 'anywhere' }}>
                  <Link to={`/return/${encodeURIComponent(jid)}/${encodeURIComponent(id)}/`}>
                    {functionLabel(fun)}
                  </Link>
                </TableCell>
                <TableCell>
                  <Chip
                    size="small"
                    variant="outlined"
                    label={success ? 'Succeeded' : 'Failed'}
                    color={success ? 'success' : 'error'}
                  />
                </TableCell>
                <TableCell>{formatTime(alter_time)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
    );
  };

  return (
    <>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'baseline', columnGap: 1, mb: 1 }}>
        <Typography variant="h6">Recent jobs</Typography>
        <Typography variant="body2" sx={{ color: 'text.secondary', flexGrow: 1 }}>
          Up to {SHOWN} from the last 7 days
        </Typography>
        <Typography variant="body2">
          <Link to={`/returns/?minion=${encodeURIComponent(minion)}`}>
            See all on the Returns page
          </Link>
        </Typography>
      </Box>
      {content()}
    </>
  );
};

export default RecentJobs;
