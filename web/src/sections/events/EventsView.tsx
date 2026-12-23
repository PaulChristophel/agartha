import React, { useMemo } from 'react';
import { Link } from 'react-router-dom';

import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import useAutoRefresh from 'src/hooks/useAutoRefresh.ts';
import useListFilters from 'src/hooks/useListFilters.ts';
import useEventPaginated from 'src/hooks/saltEvent/useEventPaginated.ts';

import ListNote from 'src/components/ListNote.tsx';
import RefreshControls from 'src/components/RefreshControls.tsx';
import PagedTable, { type Column } from 'src/components/PagedTable.tsx';

import Row from './Row.tsx';
import EventsSearch from './EventsSearch.tsx';
import { parseDataFilter, serializeDataFilter } from './dataFilter.ts';

const COLUMNS: Column[] = [
  { label: 'ID', sort: 'id' },
  { label: 'Tag', sort: 'tag' },
  { label: 'Minion ID' },
  { label: 'Master ID', sort: 'master_id' },
  { label: 'Received Time', sort: 'alter_time' },
];

const EventsView: React.FC = () => {
  const filters = useListFilters(['tag', 'master_id', 'fun', 'args']);
  const auto = useAutoRefresh();
  const { get, set, page, limit, orderBy } = filters;
  const text = get('data_query');
  // The form drops unapplied changes whenever this object changes.
  const dataFilter = useMemo(() => parseDataFilter(text || null), [text]);

  const { events, totalCount, isLoading, isUpdating, refreshing, error } = useEventPaginated(
    {
      tag: get('tag'),
      fun: get('fun'),
      args: get('args'),
      master_id: get('master_id'),
      since: get('since'),
      until: get('until'),
      order_by: orderBy,
      data_query: serializeDataFilter(dataFilter),
    },
    page,
    limit,
    { keepPrevious: true, interval: auto.interval }
  );

  // The live page has these filters too.
  const live = new URLSearchParams(
    ['tag', 'master_id'].filter((name) => get(name)).map((name) => [name, get(name)])
  ).toString();

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Events
      </Typography>

      <EventsSearch
        masterID={filters.typed.master_id}
        setMasterID={(value) => filters.type('master_id', value)}
        tag={filters.typed.tag}
        setTag={(value) => filters.type('tag', value)}
        fun={filters.typed.fun}
        setFun={(value) => filters.type('fun', value)}
        args={filters.typed.args}
        setArgs={(value) => filters.type('args', value)}
        since={get('since')}
        setSince={(value) => set('since', value)}
        until={get('until')}
        setUntil={(value) => set('until', value)}
        dataFilter={dataFilter}
        setDataFilter={(value) => set('data_query', serializeDataFilter(value) ?? '')}
      />
      <ListNote
        of="events"
        onlyLastWeek={!get('since')}
        isFiltered={filters.isFiltered}
        onClear={filters.clear}
        onSince={(since) => filters.setAll({ since, until: '' })}
      >
        <Button size="small" component={Link} to={`/events/live${live ? `?${live}` : ''}`}>
          Watch live
        </Button>
        <RefreshControls {...refreshing} isAuto={auto.isOn} onAuto={auto.setIsOn} />
      </ListNote>
      <PagedTable
        label="Events"
        columns={COLUMNS}
        emptyMessage="No events match."
        isLoading={isLoading}
        isUpdating={isUpdating}
        error={error}
        count={totalCount}
        page={page}
        limit={limit}
        orderBy={orderBy || 'id desc'}
        onChange={set}
      >
        {events.map((row) => (
          <Row key={row.id} row={row} />
        ))}
      </PagedTable>
    </Box>
  );
};

export default EventsView;
