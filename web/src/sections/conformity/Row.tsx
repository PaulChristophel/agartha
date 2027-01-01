import { Link } from 'react-router-dom';
import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Collapse from '@mui/material/Collapse';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import IconButton from '@mui/material/IconButton';
import Chip, { type ChipProps } from '@mui/material/Chip';
import CircularProgress from '@mui/material/CircularProgress';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import useHighState from 'src/hooks/highState/useHighState.ts';
import type { Conformity } from 'src/hooks/conformity/useConformities.ts';

import formatTime from 'src/utils/formatTime.ts';
import { fToNow } from 'src/utils/format-time.ts';
import { formatMinion } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

import { STATUSES } from './status.ts';

interface CountCellProps {
  id: string;
  count: number;
  /** The filter of the details page that shows these states. */
  filter: 'succeeded' | 'failed' | 'changed' | 'unchanged';
  color: ChipProps['color'];
}

const detailsPath = (id: string) => `/conformity/${encodeURIComponent(id)}`;

const CountCell: React.FC<CountCellProps> = ({ id, count, filter, color }) => (
  <TableCell>
    {count > 0 ? (
      <Chip
        clickable
        component={Link}
        to={`${detailsPath(id)}?filter=${filter}`}
        aria-label={`${count} ${filter} on ${id}`}
        variant="outlined"
        label={count}
        color={color}
      />
    ) : (
      <Chip variant="outlined" label={count} color={color} />
    )}
  </TableCell>
);

interface RowProps {
  row: Conformity;
  /** Whether the last check-in is old. */
  isStale?: boolean;
}

const Row: React.FC<RowProps> = ({ row, isStale = false }) => {
  const [open, setOpen] = useState(false);
  const hasHighstate = row.status !== 'no_highstate';
  const hasStates = hasHighstate && row.status !== 'failed_to_run';
  const { returnData, isLoading, error } = useHighState(open ? row.id : '', true, false);
  return (
    <>
      <TableRow sx={{ '& > *': { borderBottom: 'unset' } }}>
        <TableCell>
          {hasHighstate && (
            <IconButton aria-label="expand row" size="small" onClick={() => setOpen(!open)}>
              {open ? <KeyboardArrowUpIcon /> : <KeyboardArrowDownIcon />}
            </IconButton>
          )}
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={hasHighstate ? detailsPath(row.id) : `/minion/${encodeURIComponent(row.id)}`}>
            {row.id}
          </Link>
        </TableCell>
        {hasStates ? (
          <>
            <CountCell
              id={row.id}
              count={row.true_count}
              filter="succeeded"
              color={row.true_count ? 'success' : 'error'}
            />
            <CountCell
              id={row.id}
              count={row.false_count}
              filter="failed"
              color={row.false_count ? 'error' : 'success'}
            />
            <CountCell
              id={row.id}
              count={row.changed_count}
              filter="changed"
              color={row.changed_count ? 'warning' : 'info'}
            />
            <CountCell
              id={row.id}
              count={row.unchanged_count}
              filter="unchanged"
              color={row.unchanged_count ? 'info' : 'success'}
            />
          </>
        ) : (
          <TableCell colSpan={4} sx={{ color: 'text.secondary' }}>
            {hasHighstate ? 'Returned errors instead of states' : 'No highstate on record'}
          </TableCell>
        )}
        <TableCell>
          <Chip
            variant="outlined"
            label={STATUSES[row.status].label}
            color={STATUSES[row.status].color}
          />
        </TableCell>
        <TableCell>
          {row.alter_time ? (
            <Box
              component="time"
              dateTime={row.alter_time}
              title={formatTime(row.alter_time)}
              sx={{ color: isStale ? 'warning.main' : undefined }}
            >
              {fToNow(row.alter_time)}
              {isStale && ' (stale)'}
            </Box>
          ) : (
            'Never'
          )}
        </TableCell>
      </TableRow>
      <TableRow>
        <TableCell style={{ paddingBottom: 0, paddingTop: 0 }} colSpan={8}>
          <Collapse in={open} timeout="auto" unmountOnExit>
            <Box sx={{ margin: 1 }}>
              {isLoading && <CircularProgress color="success" />}
              {error && <Alert severity="error">{errorMessage(error)}</Alert>}
              {!isLoading && !error && returnData && (
                <SaltOutput
                  name={`${row.id}-highstate`}
                  maxHeight={350}
                  output={formatMinion(row.id, returnData, true)}
                  data={returnData}
                />
              )}
            </Box>
          </Collapse>
        </TableCell>
      </TableRow>
    </>
  );
};

export default Row;
