import { useState } from 'react';
import { Link } from 'react-router-dom';

import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';
import { Chip, Collapse, TableRow, TableCell, IconButton } from '@mui/material';

import type { Job } from 'src/hooks/jid/useJidPaginated.ts';
import type { JobCounts } from 'src/hooks/jid/useJobCounts.ts';

import formatTime from 'src/utils/formatTime.ts';

import FunctionCell from 'src/components/FunctionCell.tsx';

import JobResults from './JobResults.tsx';
import JobDetailsPanel from './JobDetailsPanel.tsx';
import { text, functions, describeTarget } from './jobText.ts';

interface RowProps {
  row: Job;
  /** Not there until they are loaded. */
  counts?: JobCounts;
}

export default function Row({ row, counts }: RowProps) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <TableRow sx={{ '& > *': { borderBottom: 'unset' } }}>
        <TableCell>
          <IconButton
            aria-label={`Job details for ${row.jid}`}
            aria-expanded={open}
            size="small"
            onClick={() => setOpen(!open)}
          >
            {open ? <KeyboardArrowUpIcon /> : <KeyboardArrowDownIcon />}
          </IconButton>
        </TableCell>
        <TableCell component="th" scope="row">
          <Link to={`/job/${encodeURIComponent(row.jid)}`}>{row.jid}</Link>
        </TableCell>
        <FunctionCell fun={functions(row.load?.fun)} args={row.load?.arguments} />
        <TableCell sx={{ overflowWrap: 'anywhere', maxWidth: 320 }}>
          {describeTarget(row.load)}
          {row.load?.salt_ssh && (
            <Chip size="small" variant="outlined" label="salt-ssh" sx={{ ml: 1 }} />
          )}
        </TableCell>
        <TableCell>{text(row.load?.user)}</TableCell>
        <TableCell>{counts && <JobResults jid={row.jid} counts={counts} />}</TableCell>
        <TableCell>{formatTime(row.alter_time)}</TableCell>
      </TableRow>
      <TableRow>
        <TableCell sx={{ py: 0 }} colSpan={7}>
          <Collapse in={open} timeout="auto" unmountOnExit>
            {open && <JobDetailsPanel jid={row.jid} />}
          </Collapse>
        </TableCell>
      </TableRow>
    </>
  );
}
