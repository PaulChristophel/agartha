import React, { useMemo } from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import useAutoRefresh from 'src/hooks/useAutoRefresh.ts';
import useListFilters from 'src/hooks/useListFilters.ts';
import useJobCounts, { fetchAllCounts } from 'src/hooks/jid/useJobCounts.ts';
import useJidPaginated, { fetchJobs } from 'src/hooks/jid/useJidPaginated.ts';

import { plainText } from 'src/utils/csv.ts';

import ListNote from 'src/components/ListNote.tsx';
import AccessNote from 'src/components/AccessNote.tsx';
import ExportButton from 'src/components/ExportButton.tsx';
import RefreshControls from 'src/components/RefreshControls.tsx';
import PagedTable, { type Column } from 'src/components/PagedTable.tsx';

import Row from './Row.tsx';
import JobsSearch from './JobsSearch.tsx';
import { text, functions, describeTarget } from './jobText.ts';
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
  const loadQuery = get('load_query');
  // The form drops unapplied changes whenever this object changes.
  const loadFilter = useMemo(() => parseDataFilter(loadQuery || null), [loadQuery]);

  const query = {
    filter: get('filter'),
    fun: get('fun'),
    args: get('args'),
    client: get('client'),
    load_summary: true,
    since: get('since'),
    until: get('until'),
    order_by: orderBy,
    load_query: serializeDataFilter(loadFilter),
  };
  const { jids, totalCount, isLoading, isUpdating, refreshing, error } = useJidPaginated(
    query,
    page,
    limit,
    { keepPrevious: true, interval: auto.interval }
  );

  const counts = useJobCounts(
    jids.map((job) => job.jid),
    refreshing.updatedAt
  );

  const exportJobs = async () => {
    const jobs = await fetchJobs(query);
    const results = await fetchAllCounts(jobs.map((job) => job.jid));
    return [
      [
        'Job ID',
        'Function',
        'Arguments',
        'Target',
        'User',
        'Succeeded',
        'Failed',
        'No answer',
        'Job recorded',
      ],
      ...jobs.map(({ jid, load, alter_time }) => [
        jid,
        plainText(functions(load?.fun)),
        plainText(load?.arguments),
        plainText(describeTarget(load)),
        plainText(text(load?.user)),
        results[jid]?.successful,
        results[jid]?.failed,
        results[jid]?.pending,
        alter_time,
      ]),
    ];
  };

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Jobs
      </Typography>
      <AccessNote of="jobs" />
      <ExportButton of="jobs" count={totalCount} load={exportJobs} />
      <JobsSearch
        filterName={filters.typed.filter}
        setFilterName={(value) => filters.type('filter', value)}
        fun={filters.typed.fun}
        setFun={(value) => filters.type('fun', value)}
        args={filters.typed.args}
        setArgs={(value) => filters.type('args', value)}
        client={get('client')}
        setClient={(value) => set('client', value)}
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
