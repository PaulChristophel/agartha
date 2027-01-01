import React, { useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useParams, useNavigate, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Fab from '@mui/material/Fab';
import Tab from '@mui/material/Tab';
import Grid from '@mui/material/Grid';
import Tabs from '@mui/material/Tabs';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Button from '@mui/material/Button';
import Tooltip from '@mui/material/Tooltip';
import RedoIcon from '@mui/icons-material/Redo';
import Typography from '@mui/material/Typography';
import StartIcon from '@mui/icons-material/Start';
import RefreshIcon from '@mui/icons-material/Refresh';
import PreviewIcon from '@mui/icons-material/Preview';
import CircularProgress from '@mui/material/CircularProgress';

import useAnsibleFacts from 'src/hooks/saltMinion/useAnsibleFacts.ts';
import useSaltMinionID from 'src/hooks/saltMinion/useSaltMinionID.ts';
import useCachePaginated from 'src/hooks/saltCache/useCachePaginated.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { useSaltAccess } from 'src/api/saltAccess.ts';
import { isApiError, apiClient as axios } from 'src/api/client.ts';

import PillarHidden from 'src/components/PillarHidden.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import CodeView from './CodeView.tsx';
import RecentJobs from './RecentJobs.tsx';
import DataViewer from './DataViewer.tsx';
import CommonDetails from './CommonDetails.tsx';
import NetworkDetails from './NetworkDetails.tsx';
import HardwareDetails from './HardwareDetails.tsx';
import AnsibleFactsView from './AnsibleFactsView.tsx';
import HighstatePreview from './HighstatePreview.tsx';
import { comparePath } from '../compareMinions/comparePath.ts';
import ConformityDetailsView from './ConformityDetailsView.tsx';
import {
  type Outcome,
  type Preview,
  previewOutcome,
  highstateOutcome,
} from './highstateOutcome.ts';

/** The most cached items that become tabs. */
const MAX_CACHES = 100;

interface MinionTab {
  label: string;
  /** Names the tab in the address. */
  key: string;
  id?: string;
}

const MinionDetails: React.FC<{ minionID: string }> = ({ minionID }) => {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [refreshing, setRefreshing] = useState<boolean>(false);
  const [running, setRunning] = useState<'highstate' | 'preview' | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [confirmingHighstate, setConfirmingHighstate] = useState<boolean>(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);

  // Asks for whole IDs, because a page of "web1*" could be full of rows of web10.
  const migrated = useCachePaginated({ key: `minions/${minionID}` }, 1, MAX_CACHES);
  const oldBank = useCachePaginated({ bank: `minions/${minionID}` }, 1, MAX_CACHES);
  const newCache = useCachePaginated({ key: minionID }, 1, MAX_CACHES);
  const pillarEnvs = useCachePaginated({ bank: 'pillar', key: `${minionID}:*` }, 1, MAX_CACHES);
  const cacheError = migrated.error ?? oldBank.error ?? newCache.error ?? pillarEnvs.error;
  const access = useSaltAccess();
  // The cache holds pillar too, so the server only opens it to users who can read all pillar.
  const cacheHidden =
    access?.all_pillar === false && isApiError(cacheError) && cacheError.status === 403;
  const {
    grains,
    pillar,
    pillarHidden,
    isLoading: isLoadingMinionData,
    error: minionError,
  } = useSaltMinionID(minionID);

  // The facts tab shows only when a playbook gathered facts on the minion.
  const { data: ansibleFacts, isLoading: isLoadingAnsibleFacts } = useAnsibleFacts(minionID);
  const hasAnsibleFacts = Boolean(ansibleFacts);

  const minionData = useMemo(() => ({ grains, pillar }), [grains, pillar]);

  const tabs = useMemo<MinionTab[]>(() => {
    const otherTabsByKey = new Map<string, MinionTab>();
    const builtInKeys = new Set(['data', 'grains', 'pillar', 'conformity']);
    const isBuiltInCache = (cache: { bank: string; psql_key: string }) =>
      builtInKeys.has(cache.psql_key) ||
      (builtInKeys.has(cache.bank) && cache.psql_key === minionID);
    const tabLabel = (cache: { bank: string; psql_key: string }) => {
      const pillarEnvPrefix = `${minionID}:`;

      if (cache.bank === 'pillar' && cache.psql_key.startsWith(pillarEnvPrefix)) {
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
        // The prefix keeps caches apart from the built-in tabs.
        key: `cache:${label}`,
        id: cache.id,
      });
    }

    // Grains and pillar come from /salt_minion so both old and Salt 3008 cache layouts work.
    const otherTabs = Array.from(otherTabsByKey.values()).sort((a, b) =>
      a.label.localeCompare(b.label)
    );

    // Create the final tabs array with Grains, Pillar and any Ansible facts first, other keys next,
    // and HighState last
    return [
      { label: 'Grains', key: 'grains' },
      { label: 'Pillar', key: 'pillar' },
      ...(hasAnsibleFacts ? [{ label: 'Ansible facts', key: 'ansible-facts' }] : []),
      ...otherTabs,
      { label: 'HighState', key: 'highstate' },
    ];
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

  const openTab = tabs.find(({ key }) => key === params.get('tab')) ?? tabs[0];

  const handleTabChange = (_event: React.SyntheticEvent, key: string) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      if (key === tabs[0].key) next.delete('tab');
      else next.set('tab', key);
      // It belongs to the states of the HighState tab.
      next.delete('filter');
      return next;
    });

  const renderTabContent = (tab: MinionTab) => {
    const { key } = tab;
    if (key === 'pillar' && pillarHidden) {
      return <PillarHidden>Salt doesn’t let you read the pillar of this minion.</PillarHidden>;
    }
    if (key === 'grains' || key === 'pillar') {
      return <DataViewer data={minionData[key]} />;
    }
    if (key === 'ansible-facts' && ansibleFacts) {
      return <AnsibleFactsView facts={ansibleFacts} />;
    }
    if (key === 'highstate') {
      return <ConformityDetailsView />;
    }
    return <CodeView cacheID={tab.id || ''} />;
  };

  const reloadJobs = () => queryClient.invalidateQueries({ queryKey: queryKeys.saltReturns.all() });

  const applyStates = async (kind: 'highstate' | 'preview') => {
    setRunning(kind);
    setOutcome(null);

    try {
      const { data } = await axios.post<unknown>(`/api/v1/netapi/`, {
        client: 'local',
        fun: 'state.apply',
        tgt: minionID,
        tgt_type: 'glob',
        // Conformity only counts highstates without arguments, so previews don’t change it.
        ...(kind === 'preview' && { kwarg: { test: true } }),
      });
      if (kind === 'preview') {
        const result = previewOutcome(data, minionID);
        if (result.states.length > 0) setPreview(result);
        else setOutcome(result);
      } else {
        setOutcome(highstateOutcome(data, minionID));
        void queryClient.invalidateQueries({ queryKey: queryKeys.highStates.all() });
      }
      void reloadJobs();
    } catch (err) {
      setOutcome({
        severity: 'error',
        text: `Couldn’t ${kind === 'preview' ? 'preview' : 'run'} the highstate: ${errorMessage(err)}`,
      });
    } finally {
      setRunning(null);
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
      void reloadJobs();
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
      <Button component={Link} to={comparePath(minionID)} size="small" sx={{ mb: 2 }}>
        Compare with another minion
      </Button>
      {running && (
        <Alert severity="info" sx={{ mb: 2 }}>
          {running === 'preview' ? 'The preview is running.' : 'The highstate is running.'}
        </Alert>
      )}
      {outcome && (
        <Alert severity={outcome.severity} sx={{ mb: 2 }} onClose={() => setOutcome(null)}>
          {outcome.text}
        </Alert>
      )}
      {cacheHidden && (
        <PillarHidden>
          Tabs with other cached data are missing, because only users who can read the pillar of all
          minions can see them.
        </PillarHidden>
      )}
      {cacheError && !cacheHidden && (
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
              <CommonDetails minion={minionID} grainData={grains} />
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
            <RecentJobs minion={minionID} />
          </Paper>
          <Paper sx={{ padding: 2, marginBottom: 2 }}>
            <Tabs
              aria-label="Minion data"
              variant="scrollable"
              scrollButtons="auto"
              allowScrollButtonsMobile
              value={openTab.key}
              onChange={handleTabChange}
            >
              {tabs.map((tab) => (
                <Tab label={tab.label} value={tab.key} key={tab.key} />
              ))}
            </Tabs>
          </Paper>
          <Paper sx={{ padding: 2 }} key={openTab.key}>
            {renderTabContent(openTab)}
          </Paper>
          <Grid>
            <Fab
              aria-label="Refresh minion details"
              style={{ float: 'right' }}
              color="success"
              sx={{ marginLeft: 1 }}
              onClick={handleRefresh}
              disabled={refreshing || running !== null}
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
              disabled={refreshing || running !== null}
            >
              <Tooltip title="Run highstate on minion" arrow>
                <RedoIcon />
              </Tooltip>
            </Fab>
            <Fab
              aria-label="Preview highstate on minion"
              style={{ float: 'right' }}
              color="info"
              sx={{ marginLeft: 1 }}
              onClick={() => void applyStates('preview')}
              disabled={refreshing || running !== null}
            >
              <Tooltip title="Preview highstate on minion" arrow>
                <PreviewIcon />
              </Tooltip>
            </Fab>
            <Fab
              aria-label="Run command on minion"
              style={{ float: 'right' }}
              color="primary"
              sx={{ marginLeft: 1 }}
              onClick={() => navigate(`/run?tgt=${encodeURIComponent(minionID)}`)}
            >
              <Tooltip title="Run command on minion" arrow>
                <StartIcon />
              </Tooltip>
            </Fab>
          </Grid>
        </Grid>
      </Grid>
      {preview && (
        <HighstatePreview
          minion={minionID}
          preview={preview}
          onClose={() => setPreview(null)}
          onRun={() => {
            setPreview(null);
            setConfirmingHighstate(true);
          }}
        />
      )}
      {confirmingHighstate && (
        <ConfirmDialog
          title={`Run a highstate on ${minionID}?`}
          action="Run"
          onClose={() => setConfirmingHighstate(false)}
          onConfirm={() => {
            setConfirmingHighstate(false);
            void applyStates('highstate');
          }}
        >
          <Typography>
            Salt applies all states assigned to this minion, which can change it right away.
          </Typography>
        </ConfirmDialog>
      )}
    </Box>
  );
};

/** Starts afresh for each minion, so that nothing said about one shows up on another. */
const MinionDetailsView: React.FC = () => {
  const { id = '' } = useParams();
  return <MinionDetails key={id} minionID={id} />;
};

export default MinionDetailsView;
