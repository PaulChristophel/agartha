import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import useAutoRefresh from 'src/hooks/useAutoRefresh.ts';
import useListFilters from 'src/hooks/useListFilters.ts';
import useMinionPaginated, {
  fetchAllMinions,
  type MinionQuery,
} from 'src/hooks/saltMinion/useMinionPaginated.ts';

import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSaltAccess } from 'src/api/saltAccess.ts';

import ListNote from 'src/components/ListNote.tsx';
import AccessNote from 'src/components/AccessNote.tsx';
import PillarHidden from 'src/components/PillarHidden.tsx';
import RefreshControls from 'src/components/RefreshControls.tsx';

import MinionsTable from './MinionsTable.tsx';
import MinionsSearch from './MinionsSearch.tsx';
import { toCSV, parseKeys, parseList, toKeyParam, toFilterParam } from './minionFilters.ts';

const MinionsView: React.FC = () => {
  const filters = useListFilters(['minion_id'], 50);
  const auto = useAutoRefresh();
  const access = useSaltAccess();
  const { get, set, setAll, page, limit, orderBy } = filters;
  const [isExporting, setIsExporting] = useState(false);
  const [exportError, setExportError] = useState<unknown>(null);

  const grainKeys = parseKeys(get('grain_keys'));
  const pillarKeys = parseKeys(get('pillar_keys'));
  const grainFilters = parseList(get('grain_filters'));
  const pillarFilters = parseList(get('pillar_filters'));

  const query: MinionQuery = {
    minion_id: get('minion_id'),
    jsonpath_grains: toKeyParam(grainKeys),
    jsonpath_grains_filter: toFilterParam(grainFilters),
    jsonpath_pillar: toKeyParam(pillarKeys),
    jsonpath_pillar_filter: toFilterParam(pillarFilters),
    since: get('since'),
    until: get('until'),
    order_by: orderBy,
  };
  const { minions, totalCount, isLoading, isUpdating, refreshing, error } = useMinionPaginated(
    query,
    page,
    limit,
    { keepPrevious: true, interval: auto.interval }
  );

  const exportToCSV = async () => {
    setIsExporting(true);
    setExportError(null);
    try {
      const csv = toCSV(await fetchAllMinions(query));
      downloadBlob(new Blob([csv], { type: 'text/csv;charset=utf-8' }), 'minion_data.csv');
    } catch (failure) {
      setExportError(failure);
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Minions
      </Typography>
      <AccessNote of="minions" />
      <Button
        variant="contained"
        onClick={() => void exportToCSV()}
        disabled={isExporting || totalCount === 0}
        sx={{ mb: 2 }}
      >
        {isExporting ? 'Exporting...' : 'Export to CSV'}
      </Button>
      {exportError !== null && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Couldn’t export the minions: {errorMessage(exportError)}
        </Alert>
      )}
      <MinionsSearch
        minionID={filters.typed.minion_id}
        setMinionID={(value) => filters.type('minion_id', value)}
        since={get('since')}
        setSince={(value) => set('since', value)}
        until={get('until')}
        setUntil={(value) => set('until', value)}
        grainKeys={grainKeys}
        // The list may be ordered by a value that is no longer shown.
        setGrainKeys={(keys) => setAll({ grain_keys: keys.join(','), order_by: '' })}
        grainFilters={grainFilters}
        setGrainFilters={(values) => set('grain_filters', values.join(','))}
        pillarKeys={pillarKeys}
        setPillarKeys={(keys) => setAll({ pillar_keys: keys.join(','), order_by: '' })}
        pillarFilters={pillarFilters}
        setPillarFilters={(values) => set('pillar_filters', values.join(','))}
      />
      {access && !access.all_pillar && (pillarKeys.length > 0 || pillarFilters.length > 0) && (
        <PillarHidden>
          {access.pillar_targets.length === 0
            ? 'Salt doesn’t let you read pillar, so filters treat all minions as having none.'
            : `Salt only lets you read the pillar of ${access.pillar_targets.join(', ')}. Filters treat other minions as having none.`}
        </PillarHidden>
      )}
      <ListNote
        of="minions"
        onlyLastWeek={false}
        isFiltered={filters.isFiltered}
        onClear={filters.clear}
        onSince={(since) => filters.setAll({ since, until: '' })}
      >
        <RefreshControls {...refreshing} isAuto={auto.isOn} onAuto={auto.setIsOn} />
      </ListNote>
      <MinionsTable
        minions={minions}
        // Their IDs are enough.
        loadAll={() =>
          fetchAllMinions({ ...query, jsonpath_grains: '', jsonpath_pillar: '', order_by: '' })
        }
        listID={JSON.stringify([query, page, limit])}
        isLoading={isLoading}
        isUpdating={isUpdating}
        error={error}
        count={totalCount}
        page={page}
        limit={limit}
        orderBy={orderBy || 'minion_id asc'}
        onChange={set}
      />
    </Box>
  );
};

export default MinionsView;
