import React from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';
import Chip from '@mui/material/Chip';
import Table from '@mui/material/Table';
import Paper from '@mui/material/Paper';
import Toolbar from '@mui/material/Toolbar';
import Tooltip from '@mui/material/Tooltip';
import { visuallyHidden } from '@mui/utils';
import { alpha } from '@mui/material/styles';
import MenuItem from '@mui/material/MenuItem';
import TableRow from '@mui/material/TableRow';
import Checkbox from '@mui/material/Checkbox';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import DeleteIcon from '@mui/icons-material/Delete';
import CancelIcon from '@mui/icons-material/Cancel';
import TableContainer from '@mui/material/TableContainer';
import TableSortLabel from '@mui/material/TableSortLabel';
import TablePagination from '@mui/material/TablePagination';
import CircularProgress from '@mui/material/CircularProgress';
import FingerprintIcon from '@mui/icons-material/Fingerprint';
import CheckCircleIcon from '@mui/icons-material/CheckCircle';

import { KEY_STATES, type KeyState } from './keyStates.ts';

export type Order = 'asc' | 'desc';

export interface KeyRow {
  id: string;
  name: string;
  state: KeyState;
}

interface KeysTableProps {
  rows: KeyRow[];
  totalRows: number;
  isLoading: boolean;
  emptyMessage: string;
  busy: boolean;
  selected: readonly string[];
  order: Order;
  orderBy: keyof KeyRow;
  page: number;
  rowsPerPage: number;
  emptyRows: number;
  filterText: string;
  onFilterTextChange: (event: React.ChangeEvent<HTMLInputElement>) => void;
  /** Shows only the keys in this state, or all without one. */
  state: KeyState | '';
  onStateChange: (state: KeyState | '') => void;
  onShowFingerprints: () => void;
  onAcceptKeys: () => void;
  onDeleteKeys: () => void;
  onRejectKeys: () => void;
  onSelectAllClick: (event: React.ChangeEvent<HTMLInputElement>) => void;
  onRequestSort: (event: React.MouseEvent<unknown>, property: keyof KeyRow) => void;
  onRowClick: (event: React.MouseEvent<unknown>, id: string) => void;
  onPageChange: (event: unknown, page: number) => void;
  onRowsPerPageChange: (event: React.ChangeEvent<HTMLInputElement>) => void;
}

const headCells: readonly { id: keyof KeyRow; label: string; disablePadding: boolean }[] = [
  { id: 'name', label: 'Minion ID', disablePadding: true },
  { id: 'state', label: 'State', disablePadding: false },
];

export default function KeysTable({
  rows,
  totalRows,
  isLoading,
  emptyMessage,
  busy,
  selected,
  order,
  orderBy,
  page,
  rowsPerPage,
  emptyRows,
  filterText,
  onFilterTextChange,
  state,
  onStateChange,
  onShowFingerprints,
  onAcceptKeys,
  onDeleteKeys,
  onRejectKeys,
  onSelectAllClick,
  onRequestSort,
  onRowClick,
  onPageChange,
  onRowsPerPageChange,
}: KeysTableProps) {
  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', mt: 5 }}>
        <CircularProgress color="success" />
      </Box>
    );
  }

  return (
    <Paper sx={{ width: '100%', mb: 2 }}>
      <Toolbar
        sx={{
          pl: { sm: 2 },
          pr: { xs: 1, sm: 1 },
          ...(selected.length > 0 && {
            bgcolor: (theme) =>
              alpha(theme.palette.primary.main, theme.palette.action.activatedOpacity),
          }),
        }}
      >
        <Typography sx={{ flex: '1 1 100%' }} variant={selected.length ? 'subtitle1' : 'h6'}>
          {selected.length ? `${selected.length} selected` : 'Select keys to manage them'}
        </Typography>
        {selected.length ? (
          <>
            <Tooltip title="Show fingerprints">
              <span>
                <IconButton
                  aria-label="Show fingerprints"
                  onClick={onShowFingerprints}
                  disabled={busy}
                >
                  <FingerprintIcon />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="Accept">
              <span>
                <IconButton aria-label="Accept" onClick={onAcceptKeys} disabled={busy}>
                  <CheckCircleIcon />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="Reject">
              <span>
                <IconButton aria-label="Reject" onClick={onRejectKeys} disabled={busy}>
                  <CancelIcon />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="Delete">
              <span>
                <IconButton aria-label="Delete" onClick={onDeleteKeys} disabled={busy}>
                  <DeleteIcon />
                </IconButton>
              </span>
            </Tooltip>
          </>
        ) : (
          <>
            <TextField
              select
              label="State"
              size="small"
              value={state}
              onChange={(event) => onStateChange(event.target.value as KeyState | '')}
              sx={{ minWidth: 130, mr: 1 }}
            >
              <MenuItem value="">All</MenuItem>
              {KEY_STATES.map((name) => (
                <MenuItem key={name} value={name}>
                  {name}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              value={filterText}
              onChange={onFilterTextChange}
              label="Filter by Minion ID"
              size="small"
              sx={{ minWidth: 160 }}
            />
          </>
        )}
      </Toolbar>
      <TableContainer>
        <Table sx={{ minWidth: 750 }} aria-label="minion keys" size="small">
          <TableHead>
            <TableRow>
              <TableCell padding="checkbox">
                <Checkbox
                  color="primary"
                  indeterminate={selected.length > 0 && selected.length < totalRows}
                  checked={totalRows > 0 && selected.length === totalRows}
                  onChange={onSelectAllClick}
                  slotProps={{
                    input: { 'aria-label': 'select all minions' },
                  }}
                />
              </TableCell>
              {headCells.map((headCell) => (
                <TableCell
                  key={headCell.id}
                  padding={headCell.disablePadding ? 'none' : 'normal'}
                  sortDirection={orderBy === headCell.id ? order : false}
                >
                  <TableSortLabel
                    active={orderBy === headCell.id}
                    direction={orderBy === headCell.id ? order : 'asc'}
                    onClick={(event) => onRequestSort(event, headCell.id)}
                  >
                    {headCell.label}
                    {orderBy === headCell.id && (
                      <Box component="span" sx={visuallyHidden}>
                        {order === 'desc' ? 'sorted descending' : 'sorted ascending'}
                      </Box>
                    )}
                  </TableSortLabel>
                </TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {totalRows === 0 && (
              <TableRow>
                <TableCell colSpan={3}>{emptyMessage}</TableCell>
              </TableRow>
            )}
            {rows.map((row, index) => {
              const isSelected = selected.includes(row.id);
              const labelId = `enhanced-table-checkbox-${index}`;

              return (
                <TableRow
                  hover
                  onClick={(event) => onRowClick(event, row.id)}
                  role="checkbox"
                  aria-checked={isSelected}
                  tabIndex={-1}
                  key={row.id}
                  selected={isSelected}
                  sx={{ cursor: 'pointer' }}
                >
                  <TableCell padding="checkbox">
                    <Checkbox
                      color="primary"
                      checked={isSelected}
                      slotProps={{
                        input: { 'aria-labelledby': labelId },
                      }}
                    />
                  </TableCell>
                  <TableCell component="th" id={labelId} scope="row" padding="none">
                    {row.state === 'accepted' ? (
                      <Link
                        component={RouterLink}
                        to={`/minion/${encodeURIComponent(row.name)}`}
                        // A click elsewhere in the row selects it.
                        onClick={(event) => event.stopPropagation()}
                      >
                        {row.name}
                      </Link>
                    ) : (
                      row.name
                    )}
                  </TableCell>
                  <TableCell>
                    <Chip
                      variant="outlined"
                      label={row.state}
                      color={row.state === 'accepted' ? 'success' : 'error'}
                    />
                  </TableCell>
                </TableRow>
              );
            })}
            {emptyRows > 0 && (
              <TableRow style={{ height: 33 * emptyRows }}>
                <TableCell colSpan={6} />
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        rowsPerPageOptions={[25, 50, 100, 250, 500, 1000]}
        component="div"
        count={totalRows}
        rowsPerPage={rowsPerPage}
        page={page}
        onPageChange={onPageChange}
        onRowsPerPageChange={onRowsPerPageChange}
      />
    </Paper>
  );
}
