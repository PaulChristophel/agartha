import { useState } from 'react';
import { Link } from 'react-router-dom';

import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import { Collapse, TableRow, TableCell, IconButton } from '@mui/material';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import type { JobCounts } from 'src/hooks/jid/useJobCounts.ts';
import type { Job, JobSummary } from 'src/hooks/jid/useJidPaginated.ts';

import formatTime from 'src/utils/formatTime.ts';

import FunctionCell from 'src/components/FunctionCell.tsx';

import JobResults from './JobResults.tsx';
import JobDetailsPanel from './JobDetailsPanel.tsx';

interface RowProps {
  row: Job;
  /** Not there until they are loaded. */
  counts?: JobCounts;
}

/** Salt stores whatever a job was started with, so nothing about its values is certain. */
const text = (value: unknown) =>
  value === null || value === undefined
    ? ''
    : typeof value === 'object'
      ? JSON.stringify(value)
      : String(value);

/** A command can run several functions at once. */
const functions = (fun: unknown) => (Array.isArray(fun) ? fun.map(text).join(', ') : text(fun));

const describeTarget = (load: JobSummary | null) => {
  if (!Array.isArray(load?.tgt)) return text(load?.tgt);
  const more = (load.tgt_count ?? load.tgt.length) - load.tgt.length;
  return `${load.tgt.map(text).join(', ')}${more > 0 ? ` and ${more} more` : ''}`;
};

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
