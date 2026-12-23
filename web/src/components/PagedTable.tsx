import React from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import Paper from '@mui/material/Paper';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import LinearProgress from '@mui/material/LinearProgress';
import TableContainer from '@mui/material/TableContainer';
import TableSortLabel from '@mui/material/TableSortLabel';
import TablePagination from '@mui/material/TablePagination';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

export interface Column {
  label: string;
  /** The column to order by, if the list can be ordered by it. */
  sort?: string;
}

interface PagedTableProps {
  label: string;
  columns: Column[];
  /** The headings before the columns. By default an empty one, above the buttons that expand rows. */
  leading?: React.ReactNode[];
  emptyMessage: string;
  isLoading: boolean;
  isUpdating: boolean;
  error: unknown;
  count: number;
  page: number;
  limit: number;
  /** Such as "alter_time desc". */
  orderBy: string;
  onChange: (name: 'page' | 'limit' | 'order_by', value: string) => void;
  children: React.ReactNode[];
}

/** A table that shows one page of a list whose filters are in the address. */
const PagedTable: React.FC<PagedTableProps> = ({
  label,
  columns,
  leading = [<TableCell key="expand" />],
  emptyMessage,
  isLoading,
  isUpdating,
  error,
  count,
  page,
  limit,
  orderBy,
  onChange,
  children,
}) => {
  if (isLoading) return <CircularProgress color="success" />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;

  const [orderColumn, orderDirection] = orderBy.split(' ');
  const direction = orderDirection === 'desc' ? 'desc' : 'asc';

  return (
    <Box>
      {/* Keeps its height, so that the table doesn't move. */}
      <Box sx={{ height: 4 }}>
        {isUpdating && <LinearProgress color="success" aria-label="Updating" />}
      </Box>
      <TableContainer component={Paper}>
        <Table size="small" aria-label={label} aria-busy={isUpdating}>
          <TableHead>
            <TableRow>
              {leading}
              {columns.map((column) => (
                <TableCell key={column.label}>
                  {column.sort ? (
                    <TableSortLabel
                      active={column.sort === orderColumn}
                      direction={column.sort === orderColumn ? direction : 'asc'}
                      onClick={() =>
                        onChange(
                          'order_by',
                          `${column.sort} ${column.sort === orderColumn && direction === 'asc' ? 'desc' : 'asc'}`
                        )
                      }
                    >
                      {column.label}
                    </TableSortLabel>
                  ) : (
                    column.label
                  )}
                </TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {children}
            {children.length === 0 && (
              <TableRow>
                <TableCell colSpan={columns.length + leading.length}>
                  {page > 1 ? (
                    <>
                      There is nothing on page {page}.{' '}
                      <Button size="small" onClick={() => onChange('page', '')}>
                        Go to the first page
                      </Button>
                    </>
                  ) : (
                    emptyMessage
                  )}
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
        onPageChange={(_event, next) => onChange('page', String(next + 1))}
        onRowsPerPageChange={(event) => onChange('limit', event.target.value)}
      />
    </Box>
  );
};

export default PagedTable;
