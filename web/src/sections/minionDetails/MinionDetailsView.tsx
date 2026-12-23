import { useParams, useNavigate } from 'react-router-dom';
import React, { useMemo, useState, useEffect } from 'react';

import Box from '@mui/material/Box';
import Fab from '@mui/material/Fab';
import Tab from '@mui/material/Tab';
import Grid from '@mui/material/Grid';
import Tabs from '@mui/material/Tabs';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Tooltip from '@mui/material/Tooltip';
import RedoIcon from '@mui/icons-material/Redo';
import Typography from '@mui/material/Typography';
import StartIcon from '@mui/icons-material/Start';
import RefreshIcon from '@mui/icons-material/Refresh';
import CircularProgress from '@mui/material/CircularProgress';

import useAnsibleFacts from 'src/hooks/saltMinion/useAnsibleFacts.ts';
import useSaltMinionID from 'src/hooks/saltMinion/useSaltMinionID.ts';
import useCachePaginated from 'src/hooks/saltCache/useCachePaginated.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient as axios } from 'src/api/client.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import CodeView from './CodeView.tsx';
import DataViewer from './DataViewer.tsx';
import CommonDetails from './CommonDetails.tsx';
import NetworkDetails from './NetworkDetails.tsx';
import HardwareDetails from './HardwareDetails.tsx';
import AnsibleFactsView from './AnsibleFactsView.tsx';
import ConformityDetailsView from './ConformityDetailsView.tsx';
import { type Outcome, highstateOutcome } from './highstateOutcome.ts';

/** The most cached items that become tabs. */
const MAX_CACHES = 100;

const MinionDetailsView: React.FC = () => {
  const navigate = useNavigate();
  const { id: minionID } = useParams<{ id: string }>();
  const [tabValue, setTabValue] = useState(0);
  const [tabs, setTabs] = useState<{ label: string; key: string; id?: string }[]>([]);
  const [refreshing, setRefreshing] = useState<boolean>(false);
  const [highstateRunning, setHighstateRunning] = useState<boolean>(false);
  const [confirmingHighstate, setConfirmingHighstate] = useState<boolean>(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);

  // Asks for whole IDs, because a page of "web1*" could be full of rows of web10.
  const migrated = useCachePaginated({ key: `minions/${minionID}` }, 1, MAX_CACHES);
  const oldBank = useCachePaginated({ bank: `minions/${minionID}` }, 1, MAX_CACHES);
  const newCache = useCachePaginated({ key: minionID }, 1, MAX_CACHES);
  const pillarEnvs = useCachePaginated({ bank: 'pillar', key: `${minionID}:*` }, 1, MAX_CACHES);
  const cacheError = migrated.error ?? oldBank.error ?? newCache.error ?? pillarEnvs.error;
  const {
    grains,
    pillar,
    isLoading: isLoadingMinionData,
    error: minionError,
  } = useSaltMinionID(minionID || '');

  // The facts tab shows only when a playbook gathered facts on the minion.
  const { data: ansibleFacts, isLoading: isLoadingAnsibleFacts } = useAnsibleFacts(minionID || '');
  const hasAnsibleFacts = Boolean(ansibleFacts);

  const minionData = useMemo(() => ({ grains, pillar }), [grains, pillar]);

  useEffect(() => {
    const otherTabsByKey = new Map<string, { label: string; key: string; id: string }>();
    const builtInKeys = new Set(['data', 'grains', 'pillar', 'conformity']);
    const isBuiltInCache = (cache: { bank: string; psql_key: string }) =>
      builtInKeys.has(cache.psql_key) ||
      Boolean(minionID && builtInKeys.has(cache.bank) && cache.psql_key === minionID);
    const tabLabel = (cache: { bank: string; psql_key: string }) => {
      const pillarEnvPrefix = `${minionID}:`;

      if (cache.bank === 'pillar' && minionID && cache.psql_key.startsWith(pillarEnvPrefix)) {
        return `Pillar:${cache.psql_key.slice(pillarEnvPrefix.length)}`;
      }

      if (cache.psql_key === minionID) {
        return cache.bank;
      }

      return cache.psql_key;
    };

    // Process migrated rows last so they replace legacy rows for the same tab.
    for (const cache of [
      ...oldBank.caches,
      ...newCache.caches,
      ...pillarEnvs.caches,
      ...migrated.caches,
    ]) {
      const isMigrated = cache.psql_key === `minions/${minionID}`;
      const legacy = cache.bank === `minions/${minionID}`;
      const salt3008 =
        cache.psql_key === minionID ||
        (cache.bank === 'pillar' && cache.psql_key.startsWith(`${minionID}:`));
      if (
        (!isMigrated && !legacy && !salt3008) ||
        (isMigrated ? builtInKeys.has(cache.bank) : isBuiltInCache(cache))
      ) {
        continue;
      }
      const label = isMigrated ? cache.bank : tabLabel(cache);
      otherTabsByKey.set(label, {
        label,
        key: label,
        id: cache.id,
      });
    }

    // Grains and pillar come from /salt_minion so both old and Salt 3008 cache layouts work.
    const otherTabs = Array.from(otherTabsByKey.values()).sort((a, b) =>
      a.label.localeCompare(b.label)
    );

    // Create the final tabs array with Grains, Pillar and any Ansible facts first, other keys next,
    // and HighState last
    const newTabs = [
      { label: 'Grains', key: 'grains' },
      { label: 'Pillar', key: 'pillar' },
      ...(hasAnsibleFacts ? [{ label: 'Ansible facts', key: 'ansible-facts' }] : []),
      ...otherTabs,
      { label: 'HighState', key: 'conformity' },
    ];

    setTabs(newTabs);
  }, [
    minionID,
    migrated.caches,
    newCache.caches,
    oldBank.caches,
    pillarEnvs.caches,
    hasAnsibleFacts,
  ]);

  if (
    migrated.isLoading ||
    oldBank.isLoading ||
    newCache.isLoading ||
    pillarEnvs.isLoading ||
    isLoadingMinionData ||
    isLoadingAnsibleFacts
  ) {
    return <CircularProgress color="success" />; // Render loading state if grainData is not available
  }

  const handleTabChange = (_event: React.SyntheticEvent, newValue: number) => {
    setTabValue(newValue);
  };

  const renderTabContent = (tab: { key: string; id?: string }) => {
    const { key } = tab;
    if (key === 'grains' || key === 'pillar') {
      return <DataViewer data={minionData[key]} />;
    }
    if (key === 'ansible-facts' && ansibleFacts) {
      return <AnsibleFactsView facts={ansibleFacts} />;
    }
    if (key === 'conformity') {
      return <ConformityDetailsView />; // Render ConformityDetailsView for the new tab
    }
    return <CodeView cacheID={tab.id || ''} />;
  };

  const handleHighstate = async () => {
    setConfirmingHighstate(false);
    setHighstateRunning(true);
    setOutcome(null);

    try {
      const { data } = await axios.post<unknown>(`/api/v1/netapi/`, {
        client: 'local',
        fun: 'state.apply',
        tgt: minionID,
        tgt_type: 'glob',
      });
      setOutcome(highstateOutcome(data, minionID || ''));
    } catch (err) {
      setOutcome({ severity: 'error', text: `Couldn’t run the highstate: ${errorMessage(err)}` });
    } finally {
      setHighstateRunning(false);
    }
  };

  const handleRefresh = async () => {
    setRefreshing(true);
    setOutcome(null);

    try {
      await axios.post(`/api/v1/netapi/`, [
        {
          client: 'local',
          fun: 'saltutil.refresh_grains',
          tgt: minionID,
          tgt_type: 'glob',
        },
        {
          client: 'local',
          fun: 'saltutil.refresh_pillar',
          tgt: minionID,
          tgt_type: 'glob',
        },
      ]);
    } catch (err) {
      setOutcome({ severity: 'error', text: `Couldn’t refresh the minion: ${errorMessage(err)}` });
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <Box sx={{ padding: 2 }}>
      <Typography variant="h4" gutterBottom sx={{ overflowWrap: 'anywhere' }}>
        {minionID}
      </Typography>
      {highstateRunning && (
        <Alert severity="info" sx={{ mb: 2 }}>
          The highstate is running.
        </Alert>
      )}
      {outcome && (
        <Alert severity={outcome.severity} sx={{ mb: 2 }} onClose={() => setOutcome(null)}>
          {outcome.text}
        </Alert>
      )}
      {cacheError && (
        <Alert severity="error" sx={{ mb: 2 }}>
          Some tabs may be missing, because the cached data didn’t load: {errorMessage(cacheError)}
        </Alert>
      )}
      <Grid container spacing={2}>
        <Grid
          size={{
            xs: 12,
            md: 3,
          }}
        >
          <>
            {minionError && <Alert severity="warning">{errorMessage(minionError)}</Alert>}
            <Paper sx={{ padding: 2, marginBottom: 2 }}>
              <CommonDetails minion={minionID || ''} grainData={grains} />
            </Paper>
            <Paper sx={{ padding: 2, marginBottom: 2 }}>
              <NetworkDetails grainData={grains} />
            </Paper>
            <Paper sx={{ padding: 2 }}>
              <HardwareDetails grainData={grains} />
            </Paper>
          </>
        </Grid>
        <Grid
          size={{
            xs: 12,
            md: 9,
          }}
        >
          <Paper sx={{ padding: 2, marginBottom: 2 }}>
            <Tabs value={tabValue} onChange={handleTabChange}>
              {tabs.map((tab) => (
                <Tab label={tab.label} key={tab.key} />
              ))}
            </Tabs>
          </Paper>
          {tabs.map(
            (tab, index) =>
              tabValue === index && (
                <Paper sx={{ padding: 2 }} key={tab.key}>
                  {renderTabContent(tab)}
                </Paper>
              )
          )}
          <Grid>
            <Fab
              aria-label="Refresh minion details"
              style={{ float: 'right' }}
              color="success"
              sx={{ marginLeft: 1 }}
              onClick={handleRefresh}
              disabled={refreshing || highstateRunning}
            >
              <Tooltip title="Refresh minion details" arrow>
                <RefreshIcon />
              </Tooltip>
            </Fab>
            <Fab
              aria-label="Run highstate on minion"
              style={{ float: 'right' }}
              color="secondary"
              sx={{ marginLeft: 1 }}
              onClick={() => setConfirmingHighstate(true)}
              disabled={refreshing || highstateRunning}
            >
              <Tooltip title="Run highstate on minion" arrow>
                <RedoIcon />
              </Tooltip>
            </Fab>
            <Fab
              aria-label="Run command on minion"
              style={{ float: 'right' }}
              color="primary"
              sx={{ marginLeft: 1 }}
              onClick={() => navigate(`/run?tgt=${minionID}`)}
            >
              <Tooltip title="Run command on minion" arrow>
                <StartIcon />
              </Tooltip>
            </Fab>
          </Grid>
        </Grid>
      </Grid>
      {confirmingHighstate && (
        <ConfirmDialog
          title={`Run a highstate on ${minionID}?`}
          action="Run"
          onClose={() => setConfirmingHighstate(false)}
          onConfirm={() => void handleHighstate()}
        >
          <Typography>
            Salt applies all states assigned to this minion, which can change it right away.
          </Typography>
        </ConfirmDialog>
      )}
    </Box>
  );
};

export default MinionDetailsView;
