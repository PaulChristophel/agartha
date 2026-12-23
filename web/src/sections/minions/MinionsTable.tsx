import { useNavigate } from 'react-router-dom';
import React, { useState, useEffect, useCallback } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Table from '@mui/material/Table';
import Paper from '@mui/material/Paper';
import Tooltip from '@mui/material/Tooltip';
import TableRow from '@mui/material/TableRow';
import Checkbox from '@mui/material/Checkbox';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import DeleteIcon from '@mui/icons-material/Delete';
import PlayArrow from '@mui/icons-material/PlayArrow';
import RefreshIcon from '@mui/icons-material/Refresh';
import TableContainer from '@mui/material/TableContainer';
import TableSortLabel from '@mui/material/TableSortLabel';
import TablePagination from '@mui/material/TablePagination';
import CircularProgress from '@mui/material/CircularProgress';

import useDeleteKeyDict from 'src/hooks/netapi/wheel/useDeleteKeyDict.ts';
import useMinionsPaginated from 'src/hooks/saltMinion/useMinionPaginated.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient as axios } from 'src/api/client.ts';

import NameList from 'src/components/NameList.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import Row from './Row.tsx';

interface MinionsTableProps {
  queryParams: {
    minion_id?: string;
    jsonpath_grains?: string;
    jsonpath_grains_filter?: string;
    jsonpath_pillar?: string;
    jsonpath_pillar_filter?: string;
    since?: string;
    until?: string;
    limit?: number;
    page?: number;
    order_by?: string;
  };
  setLimit: (newLimit: number) => void;
  setPage: (newPage: number) => void;
  setOrderBy: (orderBy: string) => void;
  // grainKeys: string[];
}

type Target = { id: string; minion_id: string };

const countMinions = (count: number) => (count === 1 ? '1 minion' : `${count} minions`);

const MinionsTable: React.FC<MinionsTableProps> = ({
  queryParams,
  setLimit,
  setPage,
  setOrderBy,
  // grainKeys,
}) => {
  const {
    minions,
    isLoading,
    error,
    currentPage,
    rowsPerPage,
    setCurrentPage,
    setRowsPerPage,
    totalCount,
    refetch,
  } = useMinionsPaginated(queryParams, queryParams.page || 1, queryParams.limit || 50);

  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [selectAll, setSelectAll] = useState<boolean>(false);
  const [deleting, setDeleting] = useState<boolean>(false);
  const [refreshing, setRefreshing] = useState<boolean>(false);
  // Holds the rows themselves, so that exactly the minions that were confirmed are deleted.
  const [confirming, setConfirming] = useState<Target[] | null>(null);
  const [notice, setNotice] = useState<{ severity: 'success' | 'error'; text: string } | null>(
    null
  );
  const { deleteKeys } = useDeleteKeyDict();

  const navigate = useNavigate();

  useEffect(() => {
    if (queryParams.limit && queryParams.limit !== rowsPerPage) {
      setRowsPerPage(queryParams.limit);
    }
    if (queryParams.page && queryParams.page !== currentPage) {
      setCurrentPage(queryParams.page);
    }
  }, [
    queryParams.limit,
    queryParams.page,
    rowsPerPage,
    currentPage,
    setRowsPerPage,
    setCurrentPage,
  ]);

  useEffect(() => {
    if (selectAll) {
      setSelectedIds(minions.map((row) => row.id));
    } else {
      setSelectedIds([]);
    }
  }, [selectAll, minions]);

  const handleChangePage = useCallback(
    (_event: React.MouseEvent<HTMLButtonElement, MouseEvent> | null, newPage: number) => {
      if (newPage + 1 !== currentPage) {
        setCurrentPage(newPage + 1);
        setPage(newPage + 1);
      }
    },
    [currentPage, setCurrentPage, setPage]
  );

  const handleChangeRowsPerPage = useCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      const newLimit = parseInt(event.target.value, 10);
      if (newLimit !== rowsPerPage) {
        setRowsPerPage(newLimit);
        setLimit(newLimit);
        setCurrentPage(1);
        setPage(1);
      }
    },
    [rowsPerPage, setRowsPerPage, setLimit, setCurrentPage, setPage]
  );

  const handleRequestSort = useCallback(
    (property: string) => {
      // console.log(property);
      const isAsc = queryParams.order_by === `${property} asc`;
      setOrderBy(`${property} ${isAsc ? 'desc' : 'asc'}`);
    },
    [queryParams.order_by, setOrderBy]
  );

  const handleSelect = (id: string) => {
    setSelectedIds((prev) => [...prev, id]);
  };

  const handleDeselect = (id: string) => {
    setSelectedIds((prev) => prev.filter((selectedId) => selectedId !== id));
  };

  const handleSelectAll = () => {
    setSelectAll((prev) => !prev);
  };

  const selectedRows = minions.filter((row) => selectedIds.includes(row.id));
  const nothingSelected = selectedRows.length === 0;

  const handleRun = () => {
    navigate(`/run?tgt=${selectedRows.map((row) => row.minion_id)}&tgt_type=list`);
  };

  const handleRefresh = async () => {
    setRefreshing(true);
    setNotice(null);

    const minionIds = selectedRows.map((row) => row.minion_id);

    try {
      await axios.post(`/api/v1/netapi/`, [
        {
          client: 'local_async',
          fun: 'saltutil.refresh_grains',
          tgt: minionIds,
          tgt_type: 'list',
        },
        {
          client: 'local_async',
          fun: 'saltutil.refresh_pillar',
          tgt: minionIds,
          tgt_type: 'list',
        },
      ]);
      setNotice({
        severity: 'success',
        text: `Asked ${countMinions(minionIds.length)} for new grains and pillar. Reload the list in a moment to see them.`,
      });
      setSelectedIds([]);
      setSelectAll(false);
    } catch (err) {
      setNotice({
        severity: 'error',
        text: `Couldn’t refresh ${countMinions(minionIds.length)}: ${errorMessage(err)}`,
      });
    } finally {
      setRefreshing(false);
    }
  };

  const handleDelete = async (targets: Target[]) => {
    setDeleting(true);
    setNotice(null);

    try {
      await deleteKeys({ match: { minions: targets.map((row) => row.minion_id) } });
    } catch (err) {
      // Keep the cached data, or a minion that is still accepted would drop out of the list.
      setNotice({
        severity: 'error',
        text: `Couldn’t delete the keys, so nothing was deleted: ${errorMessage(err)}`,
      });
      setDeleting(false);
      setConfirming(null);
      return;
    }

    const results = await Promise.allSettled(
      targets.map((row) => axios.delete(`/api/v1/salt_cache/uuid/${row.id}`))
    );
    const failures = results.flatMap((result, index) =>
      result.status === 'rejected'
        ? [`${targets[index].minion_id} (${errorMessage(result.reason)})`]
        : []
    );
    if (failures.length > 0) {
      setNotice({
        severity: 'error',
        text: `The keys were deleted, but not the cached data of ${failures.join(', ')}`,
      });
    }

    setDeleting(false);
    setConfirming(null);
    setSelectedIds([]);
    setSelectAll(false);
    setCurrentPage(1);
    setPage(1);
    refetch();
  };

  if (isLoading) return <CircularProgress color="success" />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;

  const grainEntries =
    minions.length > 0 && minions[0].grains ? Object.entries(minions[0].grains) : [];
  const pillarEntries =
    minions.length > 0 && minions[0].pillar ? Object.entries(minions[0].pillar) : [];

  //   function searchStringInArray (str: string, strArray: string[]) {
  //     for (let j=0; j<strArray.length; j+=1) {
  //         if (strArray[j].match(str)) return strArray[j];
  //     }
  //     return "";
  // }

  return (
    <Box>
      {notice && (
        <Alert severity={notice.severity} sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <TableContainer component={Paper}>
        <Table size="small" aria-label="collapsible table">
          <TableHead>
            <TableRow>
              <TableCell padding="checkbox">
                <Checkbox color="primary" checked={selectAll} onChange={handleSelectAll} />
              </TableCell>
              <TableCell sx={{ width: '50px' }}>
                <Box sx={{ display: 'flex', justifyContent: 'left' }}>
                  <Tooltip title="Run Job">
                    <span>
                      <IconButton aria-label="run" onClick={handleRun} disabled={nothingSelected}>
                        <PlayArrow />
                      </IconButton>
                    </span>
                  </Tooltip>
                  <Tooltip title="Refresh">
                    <span>
                      <IconButton
                        aria-label="refresh"
                        onClick={handleRefresh}
                        disabled={nothingSelected || refreshing}
                      >
                        <RefreshIcon />
                      </IconButton>
                    </span>
                  </Tooltip>
                  <Tooltip title="Delete">
                    <span>
                      <IconButton
                        aria-label="delete"
                        onClick={() => setConfirming(selectedRows)}
                        disabled={nothingSelected || selectAll || deleting}
                      >
                        <DeleteIcon />
                      </IconButton>
                    </span>
                  </Tooltip>
                </Box>
              </TableCell>
              <TableCell>
                <TableSortLabel
                  active={queryParams.order_by?.startsWith('minion_id')}
                  direction={queryParams.order_by?.endsWith('desc') ? 'desc' : 'asc'}
                  onClick={() => handleRequestSort('minion_id')}
                >
                  Minion ID
                </TableSortLabel>
              </TableCell>
              {grainEntries.map(([key]) => (
                <TableCell key={key}>
                  <TableSortLabel
                    active={queryParams.order_by?.startsWith(`grains.${key} `)}
                    direction={queryParams.order_by?.endsWith('desc') ? 'desc' : 'asc'}
                    onClick={() => handleRequestSort(`grains.${key}`)}
                  >
                    Grain: {String(key)}
                  </TableSortLabel>
                </TableCell>
              ))}
              {pillarEntries.map(([key]) => (
                <TableCell key={key}>
                  <TableSortLabel
                    active={queryParams.order_by?.startsWith(`pillar.${key} `)}
                    direction={queryParams.order_by?.endsWith('desc') ? 'desc' : 'asc'}
                    onClick={() => handleRequestSort(`pillar.${key}`)}
                  >
                    Pillar: {String(key)}
                  </TableSortLabel>
                </TableCell>
              ))}
              <TableCell>
                <TableSortLabel
                  active={queryParams.order_by?.startsWith('alter_time')}
                  direction={queryParams.order_by?.endsWith('desc') ? 'desc' : 'asc'}
                  onClick={() => handleRequestSort('alter_time')}
                >
                  Last Check-in
                </TableSortLabel>
              </TableCell>
              {/* <TableCell sx={{ width: '50px' }}>Copy</TableCell> */}
            </TableRow>
          </TableHead>
          <TableBody>
            {minions.map((row) => (
              <Row
                key={row.id}
                row={row}
                selected={selectedIds.includes(row.id)}
                onSelect={handleSelect}
                onDeselect={handleDeselect}
              />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        rowsPerPageOptions={[5, 10, 25, 50, 100, 200]}
        component="div"
        count={totalCount}
        rowsPerPage={rowsPerPage}
        page={currentPage - 1}
        onPageChange={handleChangePage}
        onRowsPerPageChange={handleChangeRowsPerPage}
      />
      {confirming && (
        <ConfirmDialog
          title={`Delete ${countMinions(confirming.length)}?`}
          action="Delete"
          color="error"
          disabled={deleting}
          onClose={() => setConfirming(null)}
          onConfirm={() => void handleDelete(confirming)}
        >
          <Typography gutterBottom>
            This deletes their Salt keys and cached data. It can’t be undone. A minion that still
            runs has to be accepted again.
          </Typography>
          <NameList names={confirming.map((row) => row.minion_id)} />
        </ConfirmDialog>
      )}
    </Box>
  );
};

export default MinionsTable;
