import { useNavigate } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import React, { useRef, useState, useEffect } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Tooltip from '@mui/material/Tooltip';
import Checkbox from '@mui/material/Checkbox';
import TableCell from '@mui/material/TableCell';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import DeleteIcon from '@mui/icons-material/Delete';
import CompareIcon from '@mui/icons-material/Compare';
import PlayArrow from '@mui/icons-material/PlayArrow';
import RefreshIcon from '@mui/icons-material/Refresh';

import type { Minion } from 'src/hooks/saltMinion/useMinionPaginated.ts';
import useDeleteKeyDict from 'src/hooks/netapi/wheel/useDeleteKeyDict.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { useSaltAccess } from 'src/api/saltAccess.ts';
import { apiClient as axios } from 'src/api/client.ts';

import NameList from 'src/components/NameList.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';
import PagedTable, { type Column } from 'src/components/PagedTable.tsx';

import Row from './Row.tsx';
import { MANY_MINIONS } from '../run/reach.ts';
import { comparePath } from '../compareMinions/comparePath.ts';

type Target = { id: string; minion_id: string };

interface MinionsTableProps {
  minions: Minion[];
  /** Loads all minions that match the filters, not only those of this page. */
  loadAll: () => Promise<Target[]>;
  /** Changes with the filters, order and page, but not when the same page is loaded again. */
  listID: string;
  isLoading: boolean;
  isUpdating: boolean;
  error: unknown;
  count: number;
  page: number;
  limit: number;
  orderBy: string;
  onChange: (name: 'page' | 'limit' | 'order_by', value: string) => void;
}

const countMinions = (count: number) => (count === 1 ? '1 minion' : `${count} minions`);

const DELETES_AT_ONCE = 10;

const MinionsTable: React.FC<MinionsTableProps> = ({
  minions,
  loadAll,
  listID,
  onChange,
  ...table
}) => {
  const queryClient = useQueryClient();
  // Without this, only the keys would be deleted, and the cached data would stay.
  const mayDelete = useSaltAccess()?.cache_flush !== false;
  const [selected, setSelected] = useState<Target[]>([]);
  /** Whether the box in the heading was ticked, and so nobody looked at each minion. */
  const [inBulk, setInBulk] = useState(false);
  /** Whether minions of other pages are selected too. */
  const [beyondPage, setBeyondPage] = useState(false);
  const [loadingAll, setLoadingAll] = useState(false);
  const [confirmingRefresh, setConfirmingRefresh] = useState(false);
  const [deleting, setDeleting] = useState<boolean>(false);
  const [refreshing, setRefreshing] = useState<boolean>(false);
  // Holds the rows themselves, so that exactly the minions that were confirmed are deleted.
  const [confirming, setConfirming] = useState<Target[] | null>(null);
  /** Typing how many there are shows that someone looked, if the minions weren't ticked one by one. */
  const [typedCount, setTypedCount] = useState('');
  const [notice, setNotice] = useState<{ severity: 'success' | 'error'; text: string } | null>(
    null
  );
  const { deleteKeys } = useDeleteKeyDict();

  const navigate = useNavigate();

  const clearSelection = () => {
    setSelected([]);
    setInBulk(false);
    setBeyondPage(false);
  };

  const shownList = useRef(listID);
  useEffect(() => {
    shownList.current = listID;
    // Actions must not apply to minions that are out of sight.
    clearSelection();
    setLoadingAll(false);
    setConfirmingRefresh(false);
  }, [listID]);

  const isSelected = (row: Target) => selected.some(({ id }) => id === row.id);
  // A minion can leave the page when it loads again.
  const selectedRows = beyondPage
    ? selected
    : selected.filter(({ id }) => minions.some((row) => row.id === id));
  const nothingSelected = selectedRows.length === 0;
  const isPageSelected = minions.length > 0 && minions.every(isSelected);

  const handleSelect = (id: string) =>
    setSelected((prev) => [...prev, ...minions.filter((row) => row.id === id)]);

  const handleDeselect = (id: string) => setSelected((prev) => prev.filter((row) => row.id !== id));

  const handleSelectPage = () => {
    if (isPageSelected) {
      clearSelection();
      return;
    }
    setSelected(minions);
    setInBulk(true);
    setBeyondPage(false);
  };

  const handleSelectAll = async () => {
    setLoadingAll(true);
    setNotice(null);
    try {
      const all = await loadAll();
      // The filters changed meanwhile, so these are the wrong minions.
      if (shownList.current !== listID) return;
      setSelected(all);
      setBeyondPage(true);
    } catch (err) {
      if (shownList.current !== listID) return;
      setNotice({
        severity: 'error',
        text: `Couldn’t select all minions: ${errorMessage(err)}`,
      });
    }
    setLoadingAll(false);
  };

  const handleRun = () => {
    const tgt = selectedRows.map((row) => row.minion_id).join(',');
    navigate(`/run?${new URLSearchParams({ tgt, tgt_type: 'list' })}`);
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
        text: `Asked ${countMinions(minionIds.length)} for new grains and pillar. Refresh the list in a moment to see them.`,
      });
      clearSelection();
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

    const results: PromiseSettledResult<unknown>[] = [];
    for (let start = 0; start < targets.length; start += DELETES_AT_ONCE) {
      const some = targets.slice(start, start + DELETES_AT_ONCE);
      results.push(
        ...(await Promise.allSettled(
          some.map((row) => axios.delete(`/api/v1/salt_cache/uuid/${row.id}`))
        ))
      );
    }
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
    clearSelection();
    if (table.page > 1) onChange('page', '');
    void queryClient.invalidateQueries({ queryKey: queryKeys.saltMinions.all() });
  };

  const keysOf = (field: 'grains' | 'pillar') => Object.keys(minions[0]?.[field] ?? {});
  const columns: Column[] = [
    { label: 'Minion ID', sort: 'minion_id' },
    ...keysOf('grains').map((key) => ({ label: `Grain: ${key}`, sort: `grains.${key}` })),
    ...keysOf('pillar').map((key) => ({ label: `Pillar: ${key}`, sort: `pillar.${key}` })),
    { label: 'Last Check-in', sort: 'alter_time' },
  ];

  return (
    <Box>
      {notice && (
        <Alert severity={notice.severity} sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      {(beyondPage || (isPageSelected && table.count > minions.length)) && (
        <Alert
          severity="info"
          sx={{ mb: 2 }}
          action={
            beyondPage ? (
              <Button color="inherit" size="small" onClick={clearSelection}>
                Select none
              </Button>
            ) : (
              <Button
                color="inherit"
                size="small"
                disabled={loadingAll || table.isUpdating}
                onClick={() => void handleSelectAll()}
              >
                {loadingAll
                  ? 'Selecting…'
                  : `Select all ${table.count.toLocaleString()} that match`}
              </Button>
            )
          }
        >
          {beyondPage
            ? `${countMinions(selectedRows.length)} selected, on all pages.`
            : `${countMinions(minions.length)} on this page selected.`}
        </Alert>
      )}
      <PagedTable
        {...table}
        label="Minions"
        columns={columns}
        leading={[
          <TableCell key="select" padding="checkbox">
            <Checkbox
              color="primary"
              checked={isPageSelected}
              indeterminate={!isPageSelected && !nothingSelected}
              onChange={handleSelectPage}
              slotProps={{ input: { 'aria-label': 'Select this page' } }}
            />
          </TableCell>,
          <TableCell key="actions" sx={{ width: '50px' }}>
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
                    onClick={() =>
                      selectedRows.length > MANY_MINIONS
                        ? setConfirmingRefresh(true)
                        : void handleRefresh()
                    }
                    disabled={nothingSelected || refreshing}
                  >
                    <RefreshIcon />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title="Compare two minions">
                <span>
                  <IconButton
                    aria-label="compare"
                    onClick={() =>
                      navigate(comparePath(selectedRows[0].minion_id, selectedRows[1].minion_id))
                    }
                    disabled={selectedRows.length !== 2}
                  >
                    <CompareIcon />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip
                title={
                  mayDelete
                    ? 'Delete'
                    : 'Deleting needs Salt’s permission to delete cached data (cache.flush)'
                }
              >
                <span>
                  <IconButton
                    aria-label="delete"
                    onClick={() => {
                      setTypedCount('');
                      setConfirming(selectedRows);
                    }}
                    disabled={nothingSelected || deleting || !mayDelete}
                  >
                    <DeleteIcon />
                  </IconButton>
                </span>
              </Tooltip>
            </Box>
          </TableCell>,
        ]}
        emptyMessage="No minions match."
        onChange={onChange}
      >
        {minions.map((row) => (
          <Row
            key={row.id}
            row={row}
            selected={isSelected(row)}
            onSelect={handleSelect}
            onDeselect={handleDeselect}
          />
        ))}
      </PagedTable>
      {confirmingRefresh && (
        <ConfirmDialog
          title={`Refresh ${countMinions(selectedRows.length)}?`}
          action="Refresh"
          onClose={() => setConfirmingRefresh(false)}
          onConfirm={() => {
            setConfirmingRefresh(false);
            void handleRefresh();
          }}
        >
          <Typography>
            The Salt master puts together the pillar of all of them at once, which can keep it busy
            for a while.
          </Typography>
        </ConfirmDialog>
      )}
      {confirming && (
        <ConfirmDialog
          title={`Delete ${countMinions(confirming.length)}?`}
          action="Delete"
          color="error"
          disabled={deleting || (inBulk && typedCount.trim() !== String(confirming.length))}
          onClose={() => setConfirming(null)}
          onConfirm={() => void handleDelete(confirming)}
        >
          <Typography gutterBottom>
            This deletes their Salt keys and cached data. It can’t be undone. A minion that still
            runs has to be accepted again.
          </Typography>
          <NameList names={confirming.map((row) => row.minion_id)} all={inBulk} />
          {inBulk && (
            <TextField
              fullWidth
              size="small"
              autoComplete="off"
              value={typedCount}
              onChange={(event) => setTypedCount(event.target.value)}
              label={`Type ${confirming.length} to delete all of them`}
              sx={{ mt: 2 }}
            />
          )}
        </ConfirmDialog>
      )}
    </Box>
  );
};

export default MinionsTable;
