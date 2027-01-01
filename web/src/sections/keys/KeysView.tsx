import React from 'react';
import { useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';

import useKeys from 'src/hooks/netapi/wheel/useKeys.ts';
import useAcceptKeyDict from 'src/hooks/netapi/wheel/useAcceptKeyDict.ts';
import useDeleteKeyDict from 'src/hooks/netapi/wheel/useDeleteKeyDict.ts';
import useRejectKeyDict from 'src/hooks/netapi/wheel/useRejectKeyDict.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { usePreferences } from 'src/api/preferences.ts';

import NameList from 'src/components/NameList.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import FingerprintsDialog from './FingerprintsDialog.tsx';
import { KEY_STATES, type KeyState } from './keyStates.ts';
import KeysTable, { type Order, type KeyRow } from './KeysTable.tsx';

interface SaltKeyMatch {
  minions?: string[];
  minions_denied?: string[];
  minions_pre?: string[];
  minions_rejected?: string[];
}

const stateOrder: Record<KeyState, number> = {
  pending: 4,
  denied: 3,
  rejected: 2,
  accepted: 1,
};

const saltKeyBucketByState: Record<KeyState, keyof SaltKeyMatch> = {
  accepted: 'minions',
  denied: 'minions_denied',
  pending: 'minions_pre',
  rejected: 'minions_rejected',
};

function createRow(name: string, state: KeyState): KeyRow {
  // A minion can have a denied key next to another one, so the name alone isn't unique.
  return { id: `${state}/${name}`, name, state };
}

function descendingComparator(a: KeyRow, b: KeyRow, orderBy: keyof KeyRow) {
  if (orderBy === 'state') {
    return stateOrder[a.state] - stateOrder[b.state];
  }
  if (b[orderBy] < a[orderBy]) return -1;
  if (b[orderBy] > a[orderBy]) return 1;
  return 0;
}

function getComparator(order: Order, orderBy: keyof KeyRow) {
  return order === 'desc'
    ? (a: KeyRow, b: KeyRow) => descendingComparator(a, b, orderBy)
    : (a: KeyRow, b: KeyRow) => -descendingComparator(a, b, orderBy);
}

function stableSort(rows: readonly KeyRow[], comparator: (a: KeyRow, b: KeyRow) => number) {
  return rows
    .map((row, index) => ({ row, index }))
    .sort((a, b) => comparator(a.row, b.row) || a.index - b.index)
    .map(({ row }) => row);
}

type KeyAction = 'accept' | 'reject' | 'delete';

const actionLabels: Record<KeyAction, string> = {
  accept: 'Accept',
  reject: 'Reject',
  delete: 'Delete',
};

const actionEffects: Record<KeyAction, string> = {
  accept: 'Some of these keys were denied or rejected. Accepting them lets these minions connect.',
  reject: 'Rejected minions can’t connect to Salt until their keys are accepted again.',
  delete: 'Deleted keys can’t be restored. A minion that still runs has to be accepted again.',
};

const countKeys = (count: number) => (count === 1 ? '1 key' : `${count} keys`);

function groupByState(rows: readonly KeyRow[]) {
  return rows.reduce<SaltKeyMatch>((match, row) => {
    const bucket = saltKeyBucketByState[row.state];
    match[bucket] = [...(match[bucket] ?? []), row.name];
    return match;
  }, {});
}

export default function KeysView() {
  const [order, setOrder] = React.useState<Order>('asc');
  const [orderBy, setOrderBy] = React.useState<keyof KeyRow>('state');
  const [selected, setSelected] = React.useState<readonly string[]>([]);
  const [page, setPage] = React.useState(0);
  const [rowsPerPage, setRowsPerPage] = React.useState(usePreferences().rows_per_page || 50);
  const [filterText, setFilterText] = React.useState('');
  // In the address, so that the dashboard can link to the keys in one state.
  const [params, setParams] = useSearchParams();
  const state = KEY_STATES.find((name) => name === params.get('state')) ?? '';
  // Holds the rows themselves, so that exactly the keys that were confirmed are changed.
  const [confirming, setConfirming] = React.useState<{ action: KeyAction; rows: KeyRow[] } | null>(
    null
  );
  const [inspecting, setInspecting] = React.useState<KeyRow[] | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [failure, setFailure] = React.useState<string | null>(null);
  const { minions, minionsDenied, minionsPre, minionsRejected, isLoading, error } = useKeys();
  const { acceptKeys } = useAcceptKeyDict();
  const { deleteKeys } = useDeleteKeyDict();
  const { rejectKeys } = useRejectKeyDict();

  const rows = React.useMemo(() => {
    const normalizedFilter = filterText.toLowerCase();
    return [
      ...minions.map((name) => createRow(name, 'accepted')),
      ...minionsDenied.map((name) => createRow(name, 'denied')),
      ...minionsPre.map((name) => createRow(name, 'pending')),
      ...minionsRejected.map((name) => createRow(name, 'rejected')),
    ].filter(
      (row) => (!state || row.state === state) && row.name.toLowerCase().includes(normalizedFilter)
    );
  }, [filterText, state, minions, minionsDenied, minionsPre, minionsRejected]);

  // Keys that are gone, or changed state, since they were selected no longer count.
  const selectedRows = React.useMemo(() => {
    const ids = new Set(selected);
    return rows.filter((row) => ids.has(row.id));
  }, [rows, selected]);

  const runAction = async (action: KeyAction, targets: KeyRow[]) => {
    setBusy(true);
    setFailure(null);
    try {
      if (action === 'accept') {
        await acceptKeys({
          match: { minions: targets.map((row) => row.name) },
          include_rejected: true,
          include_denied: true,
        });
      } else if (action === 'reject') {
        await rejectKeys({
          match: groupByState(targets),
          include_accepted: true,
          include_denied: true,
        });
      } else {
        await deleteKeys({ match: groupByState(targets) });
      }
      setSelected([]);
    } catch (err) {
      setFailure(`Couldn’t ${action} ${countKeys(targets.length)}: ${errorMessage(err)}`);
    } finally {
      setBusy(false);
      setConfirming(null);
    }
  };

  const handleAccept = () => {
    // Accepting pending keys is routine. Letting in minions that were kept out is not.
    if (selectedRows.some((row) => row.state === 'denied' || row.state === 'rejected')) {
      setConfirming({ action: 'accept', rows: selectedRows });
    } else {
      void runAction('accept', selectedRows);
    }
  };

  // The list can get shorter than the page that is open.
  const currentPage = Math.min(page, Math.max(0, Math.ceil(rows.length / rowsPerPage) - 1));
  const visibleRows = React.useMemo(
    () =>
      stableSort(rows, getComparator(order, orderBy)).slice(
        currentPage * rowsPerPage,
        currentPage * rowsPerPage + rowsPerPage
      ),
    [order, orderBy, currentPage, rows, rowsPerPage]
  );
  const emptyRows =
    currentPage > 0 ? Math.max(0, (currentPage + 1) * rowsPerPage - rows.length) : 0;

  return (
    <Box sx={{ width: '100%' }}>
      <Typography variant="h4" gutterBottom>
        Keys
      </Typography>
      {error && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Couldn’t load the keys: {errorMessage(error)}
        </Alert>
      )}
      {failure && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setFailure(null)}>
          {failure}
        </Alert>
      )}
      <KeysTable
        rows={visibleRows}
        totalRows={rows.length}
        isLoading={isLoading}
        emptyMessage={
          error
            ? 'The keys couldn’t be loaded.'
            : filterText || state
              ? 'No keys match.'
              : 'No keys yet.'
        }
        busy={busy}
        selected={selectedRows.map((row) => row.id)}
        order={order}
        orderBy={orderBy}
        page={currentPage}
        rowsPerPage={rowsPerPage}
        emptyRows={emptyRows}
        filterText={filterText}
        onFilterTextChange={(event) => {
          setFilterText(event.target.value);
          setPage(0);
        }}
        state={state}
        onStateChange={(next) => {
          setParams(
            (current) => {
              if (next) current.set('state', next);
              else current.delete('state');
              return current;
            },
            { replace: true }
          );
          setPage(0);
        }}
        onShowFingerprints={() => setInspecting(selectedRows)}
        onAcceptKeys={handleAccept}
        onDeleteKeys={() => setConfirming({ action: 'delete', rows: selectedRows })}
        onRejectKeys={() => setConfirming({ action: 'reject', rows: selectedRows })}
        onSelectAllClick={(event) =>
          setSelected(event.target.checked ? rows.map(({ id }) => id) : [])
        }
        onRequestSort={(_event, property) => {
          setOrder(orderBy === property && order === 'asc' ? 'desc' : 'asc');
          setOrderBy(property);
        }}
        onRowClick={(_event, id) =>
          setSelected((current) =>
            current.includes(id)
              ? current.filter((selectedId) => selectedId !== id)
              : [...current, id]
          )
        }
        onPageChange={(_event, nextPage) => setPage(nextPage)}
        onRowsPerPageChange={(event) => {
          setRowsPerPage(parseInt(event.target.value, 10));
          setPage(0);
        }}
      />
      {inspecting && <FingerprintsDialog rows={inspecting} onClose={() => setInspecting(null)} />}
      {confirming && (
        <ConfirmDialog
          title={`${actionLabels[confirming.action]} ${countKeys(confirming.rows.length)}?`}
          action={actionLabels[confirming.action]}
          color={confirming.action === 'accept' ? 'primary' : 'error'}
          disabled={busy}
          onClose={() => setConfirming(null)}
          onConfirm={() => void runAction(confirming.action, confirming.rows)}
        >
          <Typography gutterBottom>{actionEffects[confirming.action]}</Typography>
          <NameList names={confirming.rows.map((row) => `${row.name} (${row.state})`)} />
        </ConfirmDialog>
      )}
    </Box>
  );
}
