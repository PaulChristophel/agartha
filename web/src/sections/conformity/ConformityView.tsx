import { useSearchParams } from 'react-router-dom';
import React, { useRef, useState, useEffect } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import useDebounce from 'src/hooks/useDebounce.ts';
import useConformityRefresh from 'src/hooks/conformity/useConformityRefresh.ts';
import { useConformitySummary } from 'src/hooks/conformity/useConformitySummary.ts';
import {
  useConformities,
  fetchAllConformities,
  type ConformityStatus,
} from 'src/hooks/conformity/useConformities.ts';

import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { usePreferences } from 'src/api/preferences.ts';

import AccessNote from 'src/components/AccessNote.tsx';
import SavedFilters from 'src/components/savedFilters/SavedFilters.tsx';

import DataAge from './DataAge.tsx';
import SummaryBar from './SummaryBar.tsx';
import FailingStates from './FailingStates.tsx';
import ConformityTable from './ConformityTable.tsx';
import ConformityTrend from './ConformityTrend.tsx';
import { STATUSES, STATUS_NAMES } from './status.ts';
import ConformitySearch from './ConformitySearch.tsx';

/** The worst status first, and then the most failures. */
const DEFAULT_ORDER = 'status asc,false_count desc';

const parseStatus = (params: URLSearchParams): ConformityStatus | undefined => {
  // Older links have success instead.
  if (!params.has('status') && params.get('success') === 'true') return 'conforming';
  if (!params.has('status') && params.get('success') === 'false') return 'non_conforming';
  return STATUS_NAMES.find((name) => name === params.get('status'));
};

const NO_FILTERS = {
  id: '',
  status: '',
  success: '',
  changed: '',
  stale: '',
  since: '',
  until: '',
};

/** Turns the local time from an input into UTC. */
const toTime = (local: string | null) => {
  const time = new Date(local ?? '');
  return Number.isNaN(time.getTime()) ? undefined : time.toISOString();
};

/** Searches match the start of an ID. Older links may end in any number of wildcards. */
const withoutTrailingWildcards = (id: string | null) => (id ?? '').trim().replace(/\*+$/, '');

const ConformityView: React.FC = () => {
  const { rows_per_page: preferredRows } = usePreferences();
  const [params, setParams] = useSearchParams();
  const { refresh, isRefreshing, error: refreshError } = useConformityRefresh();
  const [isExporting, setIsExporting] = useState(false);
  const [exportError, setExportError] = useState<unknown>(null);

  // The address holds all filters, so that links, reloads and the Back button work.
  const id = withoutTrailingWildcards(params.get('id'));
  const status = parseStatus(params);
  const changed = params.get('changed') === 'true' || undefined;
  const stale = params.get('stale') === 'true' || undefined;
  const page = Math.max(1, Math.floor(Number(params.get('page'))) || 1);
  const limit = Math.max(1, Math.floor(Number(params.get('limit'))) || preferredRows || 50);
  const orderBy = params.get('order_by') || DEFAULT_ORDER;

  const update = (values: Record<string, string>, replace = false) =>
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        if (!('page' in values)) next.delete('page');
        Object.entries(values).forEach(([name, value]) => {
          if (value) next.set(name, value);
          else next.delete(name);
        });
        return next;
      },
      { replace }
    );

  const [search, setSearch] = useState(id);
  const wanted = withoutTrailingWildcards(useDebounce(search, 300));
  const written = useRef(id);
  useEffect(() => {
    if (wanted === written.current) return;
    written.current = wanted;
    // Typing doesn't add to the history.
    update({ id: wanted }, true);
    // Only typing changes the address here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wanted]);
  useEffect(() => {
    if (id === written.current) return;
    // The ID changed by other means than typing, such as the Back button.
    written.current = id;
    setSearch(id);
  }, [id]);

  const filter = {
    id: id ? `${id}*` : undefined,
    status,
    changed,
    stale,
    since: toTime(params.get('since')),
    until: toTime(params.get('until')),
    order_by: orderBy,
  };
  const { data, error, isPending } = useConformities({ ...filter, page, limit });

  const { data: summary, error: summaryError } = useConformitySummary();

  /** Replaces all filters at once. */
  const filterBy = (values: Partial<typeof NO_FILTERS>) => {
    setSearch('');
    written.current = '';
    update({ ...NO_FILTERS, ...values });
  };

  const exportToCSV = async () => {
    setIsExporting(true);
    setExportError(null);
    try {
      const rows = (await fetchAllConformities(filter)).map((row) => [
        row.id,
        row.true_count,
        row.false_count,
        row.changed_count,
        row.unchanged_count,
        row.success,
        STATUSES[row.status].label,
        row.alter_time ?? '',
      ]);
      const header = [
        'Minion ID',
        'Successes',
        'Failures',
        'Changed',
        'Unchanged',
        'Conforming',
        'Status',
        'Alter Time',
      ];
      const csv = [header, ...rows].map((row) => row.join(',')).join('\n');
      downloadBlob(new Blob([csv], { type: 'text/csv;charset=utf-8' }), 'conformity_data.csv');
    } catch (failure) {
      setExportError(failure);
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Conformity
      </Typography>
      <AccessNote of="jobs" />
      <Button
        variant="contained"
        onClick={() => void exportToCSV()}
        disabled={isExporting}
        sx={{ mb: 2 }}
      >
        {isExporting ? 'Exporting...' : 'Export to CSV'}
      </Button>
      <Button variant="outlined" onClick={refresh} sx={{ mb: 2, ml: 1 }} disabled={isRefreshing}>
        {isRefreshing ? 'Refreshing...' : 'Refresh Table'}
      </Button>
      <Box sx={{ display: 'inline-block', mb: 2, ml: 1 }}>
        <SavedFilters page="conformity" />
      </Box>
      {refreshError && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Couldn’t refresh the table: {errorMessage(refreshError)}
        </Alert>
      )}
      {exportError !== null && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Couldn’t export the table: {errorMessage(exportError)}
        </Alert>
      )}
      {summaryError && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Couldn’t load the summary: {errorMessage(summaryError)}
        </Alert>
      )}
      {summary?.refreshed_at && <DataAge refreshedAt={summary.refreshed_at} />}
      {summary && (
        <SummaryBar
          summary={summary}
          current={{ status, changed, stale }}
          onSelect={(selected) =>
            filterBy({
              status: selected.status ?? '',
              changed: selected.changed ? 'true' : '',
              stale: selected.stale ? 'true' : '',
            })
          }
        />
      )}
      <ConformityTrend />
      {summary && summary.non_conforming > 0 && <FailingStates />}
      <ConformitySearch
        minionID={search}
        setMinionID={setSearch}
        status={status ?? ''}
        since={params.get('since') ?? ''}
        until={params.get('until') ?? ''}
        setFilter={(name, value) =>
          update({ [name]: value, ...(name === 'status' && { success: '' }) })
        }
        isFiltered={Boolean(changed || stale)}
        onClear={() => filterBy({})}
      />
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {data && !error && (
        <ConformityTable
          rows={data.results}
          summary={summary}
          count={data.paging.count}
          page={page}
          limit={limit}
          orderBy={orderBy}
          setPage={(next) => update({ page: String(next) })}
          setLimit={(next) => update({ limit: String(next) })}
          setOrderBy={(next) => update({ order_by: next })}
        />
      )}
    </Box>
  );
};

export default ConformityView;
