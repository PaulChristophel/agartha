import { Link } from 'react-router-dom';
import React, { useState, useEffect } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Collapse from '@mui/material/Collapse';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import IconButton from '@mui/material/IconButton';
import CircularProgress from '@mui/material/CircularProgress';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import useSaltEvent from 'src/hooks/saltEvent/useSaltEvent.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatPayload } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

import { EventTag, EventMinion } from './tagLinks.tsx';

interface RowProps {
  row: {
    id: number;
    tag?: string;
    master_id?: string;
    alter_time: string;
  };
}

const Row: React.FC<RowProps> = ({ row }) => {
  const [open, setOpen] = useState(false);
  const [fetchData, setFetchData] = useState(false);
  const { eventData, isLoading, error } = useSaltEvent(fetchData ? row.id : 0);
  useEffect(() => {
    if (open) {
      setFetchData(true);
    }
  }, [open]);

  return (
    <>
      <TableRow sx={{ '& > *': { borderBottom: 'unset' } }}>
        <TableCell>
          <IconButton aria-label="expand row" size="small" onClick={() => setOpen(!open)}>
            {open ? <KeyboardArrowUpIcon /> : <KeyboardArrowDownIcon />}
          </IconButton>
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={`/event/${row.id}`}>{row.id}</Link>
        </TableCell>
        <TableCell>
          <EventTag tag={row.tag || ''} />
        </TableCell>
        <TableCell>
          <EventMinion tag={row.tag || ''} />
        </TableCell>
        <TableCell>{row.master_id}</TableCell>
        <TableCell>{formatTime(row.alter_time)}</TableCell>
      </TableRow>
      <TableRow>
        <TableCell style={{ paddingBottom: 0, paddingTop: 0 }} colSpan={6}>
          <Collapse in={open} timeout="auto" unmountOnExit>
            <Box sx={{ margin: 1 }}>
              {isLoading && <CircularProgress color="success" />}
              {error && <Alert severity="error">{errorMessage(error)}</Alert>}
              {!isLoading && !error && eventData && (
                <SaltOutput
                  name={`event-${row.id}`}
                  maxHeight={350}
                  output={formatPayload(eventData)}
                  data={eventData}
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
