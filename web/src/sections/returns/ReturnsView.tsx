import React, { useMemo } from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import useAutoRefresh from 'src/hooks/useAutoRefresh.ts';
import useListFilters from 'src/hooks/useListFilters.ts';
import useReturnPaginated, { fetchReturns } from 'src/hooks/saltReturn/useReturnPaginated.ts';

import { plainText } from 'src/utils/csv.ts';
import { functionLabel } from 'src/utils/saltFunctions.ts';

import ListNote from 'src/components/ListNote.tsx';
import AccessNote from 'src/components/AccessNote.tsx';
import ExportButton from 'src/components/ExportButton.tsx';
import RefreshControls from 'src/components/RefreshControls.tsx';
import PagedTable, { type Column } from 'src/components/PagedTable.tsx';

import Row from './Row.tsx';
import ReturnsSearch from './ReturnsSearch.tsx';
import { parseReturnFilter, serializeReturnFilter } from './returnFilter.ts';

const COLUMNS: Column[] = [
  { label: 'Job ID', sort: 'jid' },
  { label: 'Minion ID', sort: 'id' },
  { label: 'Function', sort: 'fun' },
  { label: 'Result', sort: 'success' },
  { label: 'Received Time', sort: 'alter_time' },
];

const parseSuccess = (success: string): boolean | undefined => {
  if (success === 'true') return true;
  if (success === 'false') return false;
  return undefined;
};

const ReturnsView: React.FC = () => {
  const filters = useListFilters(['jid', 'id', 'args']);
  const auto = useAutoRefresh();
  const { get, set, page, limit, orderBy } = filters;
  // Links from a minion ask for its whole ID, so that web1 doesn't show web10 too.
  const minion = get('minion');
  const text = get('return_query');
  // The form drops unapplied changes whenever this object changes.
  const returnFilter = useMemo(() => parseReturnFilter(text || null), [text]);

  const query = {
    id: get('id'),
    minion,
    jid: get('jid'),
    fun: get('fun'),
    args: get('args'),
    success: parseSuccess(get('success')),
    load_return: false,
    load_full_ret: false,
    load_arguments: true,
    since: get('since'),
    until: get('until'),
    order_by: orderBy,
    return_query: serializeReturnFilter(returnFilter),
  };
  const { returns, totalCount, isLoading, isUpdating, refreshing, error } = useReturnPaginated(
    query,
    page,
    limit,
    { keepPrevious: true, interval: auto.interval }
  );

  const exportReturns = async () => [
    ['Job ID', 'Minion ID', 'Function', 'Arguments', 'Result', 'Received'],
    ...(await fetchReturns(query)).map((row) => [
      row.jid,
      plainText(row.id),
      plainText(functionLabel(row.fun)),
      plainText(row.arguments),
      row.success ? 'Succeeded' : 'Failed',
      row.alter_time,
    ]),
  ];

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Returns
      </Typography>
      <AccessNote of="jobs" />
      <ExportButton of="returns" count={totalCount} load={exportReturns} />
      <ReturnsSearch
        minionID={minion || filters.typed.id}
        isWholeID={Boolean(minion)}
        setMinionID={(value) =>
          // Changing the ID searches for the start of one again.
          minion ? filters.setAll({ minion: '', id: value }) : filters.type('id', value)
        }
        jidString={filters.typed.jid}
        setJidString={(value) => filters.type('jid', value)}
        fun={get('fun')}
        setFun={(value) => set('fun', value)}
        args={filters.typed.args}
        setArgs={(value) => filters.type('args', value)}
        success={get('success')}
        setSuccess={(value) => set('success', value)}
        since={get('since')}
        setSince={(value) => set('since', value)}
        until={get('until')}
        setUntil={(value) => set('until', value)}
        returnFilter={returnFilter}
        setReturnFilter={(value) => set('return_query', serializeReturnFilter(value) ?? '')}
      />
      <ListNote
        of="returns"
        onlyLastWeek={!get('since') && !get('jid')}
        isFiltered={filters.isFiltered}
        onClear={filters.clear}
        onSince={(since) => filters.setAll({ since, until: '' })}
      >
        <RefreshControls {...refreshing} isAuto={auto.isOn} onAuto={auto.setIsOn} />
      </ListNote>
      <PagedTable
        label="Returns"
        columns={COLUMNS}
        emptyMessage="No returns match."
        isLoading={isLoading}
        isUpdating={isUpdating}
        error={error}
        count={totalCount}
        page={page}
        limit={limit}
        orderBy={orderBy || 'alter_time desc'}
        onChange={set}
      >
        {returns.map((row) => (
          <Row key={`${row.jid}/${row.id}`} row={row} />
        ))}
      </PagedTable>
    </Box>
  );
};

export default ReturnsView;
