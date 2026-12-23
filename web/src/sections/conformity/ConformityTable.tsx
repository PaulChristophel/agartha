import React from 'react';

import Box from '@mui/material/Box';
import Paper from '@mui/material/Paper';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableContainer from '@mui/material/TableContainer';
import TableSortLabel from '@mui/material/TableSortLabel';
import TablePagination from '@mui/material/TablePagination';

import type { Conformity } from 'src/hooks/conformity/useConformities.ts';
import { isStale, type ConformitySummary } from 'src/hooks/conformity/useConformitySummary.ts';

import Row from './Row.tsx';

type Direction = 'asc' | 'desc';

/** Each column with the direction that its first click sorts in. */
const COLUMNS: [name: string, label: string, first: Direction][] = [
  ['id', 'Minion ID', 'asc'],
  ['true_count', 'Successes', 'desc'],
  ['false_count', 'Failures', 'desc'],
  ['changed_count', 'Changed', 'desc'],
  ['unchanged_count', 'Unchanged', 'desc'],
  ['status', 'Status', 'asc'],
  ['alter_time', 'Check-in', 'desc'],
];

interface ConformityTableProps {
  rows: Conformity[];
  summary?: ConformitySummary;
  count: number;
  page: number;
  limit: number;
  orderBy: string;
  setPage: (page: number) => void;
  setLimit: (limit: number) => void;
  setOrderBy: (orderBy: string) => void;
}

const ConformityTable: React.FC<ConformityTableProps> = ({
  rows,
  summary,
  count,
  page,
  limit,
  orderBy,
  setPage,
  setLimit,
  setOrderBy,
}) => {
  const [sorted, sortedDirection] = orderBy.split(',')[0].split(' ');
  const direction: Direction = sortedDirection === 'desc' ? 'desc' : 'asc';

  return (
    <Box>
      <TableContainer component={Paper}>
        <Table size="small" aria-label="Conformity">
          <TableHead>
            <TableRow>
              <TableCell />
              {COLUMNS.map(([name, label, first]) => {
                const active = sorted === name;
                const opposite = direction === 'asc' ? 'desc' : 'asc';
                return (
                  <TableCell key={name} sortDirection={active ? direction : false}>
                    <TableSortLabel
                      active={active}
                      direction={active ? direction : first}
                      onClick={() => setOrderBy(`${name} ${active ? opposite : first}`)}
                    >
                      {label}
                    </TableSortLabel>
                  </TableCell>
                );
              })}
            </TableRow>
          </TableHead>
          <TableBody>
            {rows.map((row) => (
              <Row key={row.id} row={row} isStale={isStale(row.alter_time, summary)} />
            ))}
            {rows.length === 0 && (
              <TableRow>
                <TableCell colSpan={COLUMNS.length + 1}>
                  {page > 1 ? 'There are no minions on this page.' : 'No minions match.'}
                  {page > 1 && <Button onClick={() => setPage(1)}>Go to the first page</Button>}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        rowsPerPageOptions={[5, 10, 25, 50, 100, 200]}
        component="div"
        count={count}
        rowsPerPage={limit}
        page={Math.min(page - 1, Math.max(0, Math.ceil(count / limit) - 1))}
        onPageChange={(_event, next) => setPage(next + 1)}
        onRowsPerPageChange={(event) => setLimit(Number(event.target.value))}
      />
    </Box>
  );
};

export default ConformityTable;
