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

import useSaltReturn from 'src/hooks/saltReturn/useSaltReturn.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';
import { functionLabel } from 'src/utils/saltFunctions.ts';
import { formatMinion, isStateFunction } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import FunctionCell from 'src/components/FunctionCell.tsx';
import PillarHidden from 'src/components/PillarHidden.tsx';

interface RowProps {
  row: {
    alter_time: string;
    id?: string;
    jid?: string;
    fun?: string;
    arguments?: string;
    success?: boolean;
    load_return?: boolean;
    load_full_ret?: boolean;
  };
}

const Row: React.FC<RowProps> = ({ row }) => {
  const [open, setOpen] = useState(false);
  const { returnData, pillarHidden, isLoading, error } = useSaltReturn(
    open ? row.jid || '' : '',
    open ? row.id || '' : '',
    true,
    false
  );
  return (
    <>
      <TableRow sx={{ '& > *': { borderBottom: 'unset' } }}>
        <TableCell>
          <IconButton aria-label="expand row" size="small" onClick={() => setOpen(!open)}>
            {open ? <KeyboardArrowUpIcon /> : <KeyboardArrowDownIcon />}
          </IconButton>
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={`/return/${row.jid}/${row.id}/`}>{row.jid}</Link>
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={`/minion/${row.id}/`}>{row.id}</Link>
        </TableCell>
        <FunctionCell fun={functionLabel(row.fun ?? '')} args={row.arguments} />
        <TableCell>
          <Chip
            variant="outlined"
            label={row.success === undefined ? 'Unknown' : row.success ? 'Succeeded' : 'Failed'}
            color={row.success === undefined ? 'default' : row.success ? 'success' : 'error'}
          />
        </TableCell>
        <TableCell>{formatTime(row.alter_time)}</TableCell>
      </TableRow>
      <TableRow>
        <TableCell style={{ paddingBottom: 0, paddingTop: 0 }} colSpan={6}>
          <Collapse in={open} timeout="auto" unmountOnExit>
            <Box sx={{ margin: 1 }}>
              {isLoading && <CircularProgress color="success" />}
              {error && <Alert severity="error">{errorMessage(error)}</Alert>}
              {pillarHidden && (
                <PillarHidden>
                  This return contains pillar that Salt doesn’t let you read.
                </PillarHidden>
              )}
              {!isLoading && !error && !pillarHidden && (
                <SaltOutput
                  name={`${row.id}-${row.jid}`}
                  maxHeight={350}
                  output={formatMinion(row.id || '', returnData, isStateFunction(row.fun))}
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
