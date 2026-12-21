import { Link } from 'react-router-dom';
import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Collapse from '@mui/material/Collapse';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import IconButton from '@mui/material/IconButton';
import CircularProgress from '@mui/material/CircularProgress';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import useHighState from 'src/hooks/highState/useHighState.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatMinion } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

interface RowProps {
  row: {
    alter_time: string;
    true_count: number;
    false_count: number;
    changed_count: number;
    unchanged_count: number;
    success?: boolean;
    id?: string;
  };
}

const Row: React.FC<RowProps> = ({ row }) => {
  const [open, setOpen] = useState(false);
  const { returnData, isLoading, error } = useHighState(open ? row.id || '' : '', true, false);
  return (
    <>
      <TableRow sx={{ '& > *': { borderBottom: 'unset' } }}>
        <TableCell>
          <IconButton aria-label="expand row" size="small" onClick={() => setOpen(!open)}>
            {open ? <KeyboardArrowUpIcon /> : <KeyboardArrowDownIcon />}
          </IconButton>
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={`/conformity/${row.id}/`}>{row.id}</Link>
        </TableCell>
        <TableCell>
          <Chip
            variant="outlined"
            label={row.true_count.toString() || 'N/A'}
            color={row.true_count ? 'success' : 'error'}
          />
        </TableCell>
        <TableCell>
          <Chip
            variant="outlined"
            label={row.false_count.toString() || 'N/A'}
            color={row.false_count ? 'error' : 'success'}
          />
        </TableCell>
        <TableCell>
          <Chip
            variant="outlined"
            label={row.changed_count.toString() || 'N/A'}
            color={row.changed_count ? 'warning' : 'info'}
          />
        </TableCell>
        <TableCell>
          <Chip
            variant="outlined"
            label={row.unchanged_count.toString() || 'N/A'}
            color={row.unchanged_count ? 'info' : 'success'}
          />
        </TableCell>
        <TableCell>
          <Chip
            variant="outlined"
            label={String(row.success) || 'N/A'}
            color={row.success ? 'success' : 'error'}
          />
        </TableCell>
        <TableCell>{formatTime(row.alter_time)}</TableCell>
      </TableRow>
      <TableRow>
        <TableCell style={{ paddingBottom: 0, paddingTop: 0 }} colSpan={8}>
          <Collapse in={open} timeout="auto" unmountOnExit>
            <Box sx={{ margin: 1 }}>
              {isLoading && <CircularProgress color="success" />}
              {error && <Alert severity="error">{errorMessage(error)}</Alert>}
              {!isLoading && !error && returnData && (
                <SaltOutput
                  maxHeight={350}
                  output={formatMinion(row.id || '', returnData, true)}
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
