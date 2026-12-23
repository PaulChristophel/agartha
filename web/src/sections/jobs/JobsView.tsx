import React, { useMemo } from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import useAutoRefresh from 'src/hooks/useAutoRefresh.ts';
import useListFilters from 'src/hooks/useListFilters.ts';
import useJobCounts from 'src/hooks/jid/useJobCounts.ts';
import useJidPaginated from 'src/hooks/jid/useJidPaginated.ts';

import ListNote from 'src/components/ListNote.tsx';
import AccessNote from 'src/components/AccessNote.tsx';
import RefreshControls from 'src/components/RefreshControls.tsx';
import PagedTable, { type Column } from 'src/components/PagedTable.tsx';

import Row from './Row.tsx';
import JobsSearch from './JobsSearch.tsx';
import { parseDataFilter, serializeDataFilter } from '../events/dataFilter.ts';

const COLUMNS: Column[] = [
  { label: 'Job ID', sort: 'jid' },
  { label: 'Function' },
  { label: 'Target' },
  { label: 'User' },
  { label: 'Results' },
  { label: 'Job recorded', sort: 'alter_time' },
];

/** From this many digits on, a job ID is searched for in all jobs, not only those of the last week. */
const SEARCHES_ALL = 6;

const JobsView: React.FC = () => {
  const filters = useListFilters(['filter', 'fun', 'args']);
  const auto = useAutoRefresh();
  const { get, set, page, limit, orderBy } = filters;
  const text = get('load_query');
  // The form drops unapplied changes whenever this object changes.
  const loadFilter = useMemo(() => parseDataFilter(text || null), [text]);

  const { jids, totalCount, isLoading, isUpdating, refreshing, error } = useJidPaginated(
    {
      filter: get('filter'),
      fun: get('fun'),
      args: get('args'),
      load_summary: true,
      since: get('since'),
      until: get('until'),
      order_by: orderBy,
      load_query: serializeDataFilter(loadFilter),
    },
    page,
    limit,
    { keepPrevious: true, interval: auto.interval }
  );

  const counts = useJobCounts(
    jids.map((job) => job.jid),
    refreshing.updatedAt
  );

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Jobs
      </Typography>
      <AccessNote of="jobs" />
      <JobsSearch
        filterName={filters.typed.filter}
        setFilterName={(value) => filters.type('filter', value)}
        fun={filters.typed.fun}
        setFun={(value) => filters.type('fun', value)}
        args={filters.typed.args}
        setArgs={(value) => filters.type('args', value)}
        since={get('since')}
        setSince={(value) => set('since', value)}
        until={get('until')}
        setUntil={(value) => set('until', value)}
        loadFilter={loadFilter}
        setLoadFilter={(value) => set('load_query', serializeDataFilter(value) ?? '')}
      />
      <ListNote
        of="jobs"
        onlyLastWeek={!get('since') && get('filter').length < SEARCHES_ALL}
        isFiltered={filters.isFiltered}
        onClear={filters.clear}
        onSince={(since) => filters.setAll({ since, until: '' })}
      >
        <RefreshControls {...refreshing} isAuto={auto.isOn} onAuto={auto.setIsOn} />
      </ListNote>
      <PagedTable
        label="Jobs"
        columns={COLUMNS}
        emptyMessage="No jobs match."
        isLoading={isLoading}
        isUpdating={isUpdating}
        error={error}
        count={totalCount}
        page={page}
        limit={limit}
        orderBy={orderBy || 'alter_time desc'}
        onChange={set}
      >
        {jids.map((row) => (
          <Row key={row.jid} row={row} counts={counts?.[row.jid]} />
        ))}
      </PagedTable>
    </Box>
  );
};

export default JobsView;
