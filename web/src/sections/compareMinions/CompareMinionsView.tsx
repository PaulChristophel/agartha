import React, { useMemo } from 'react';
import { Link, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import SwapHorizIcon from '@mui/icons-material/SwapHoriz';
import CircularProgress from '@mui/material/CircularProgress';

import useHighState from 'src/hooks/highState/useHighState.ts';
import useSaltMinionID from 'src/hooks/saltMinion/useSaltMinionID.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { isApiError } from 'src/api/client.ts';

import PillarHidden from 'src/components/PillarHidden.tsx';

import MinionField from './MinionField.tsx';
import DifferenceTable from './DifferenceTable.tsx';
import { statesOf } from '../conformityDetails/states.ts';
import { compareData, compareStates } from './differences.ts';

type Minions = [string, string];

const TABS = [
  ['grains', 'Grains'],
  ['pillar', 'Pillar'],
  ['highstate', 'Last highstate'],
] as const;

const failure = (minion: string, error: Error | null, missing: string) =>
  error &&
  `${minion}: ${isApiError(error) && error.status === 404 ? missing : errorMessage(error)}`;

const Problems: React.FC<{ of: (string | null)[] }> = ({ of }) =>
  of.filter(Boolean).map((text, index) => (
    <Alert key={index} severity="warning" sx={{ mb: 1 }}>
      {text}
    </Alert>
  ));

const Data: React.FC<{ kind: 'grains' | 'pillar'; minions: Minions }> = ({ kind, minions }) => {
  const left = useSaltMinionID(minions[0]);
  const right = useSaltMinionID(minions[1]);
  const [a, b] = [left[kind], right[kind]];
  const rows = useMemo(() => compareData(a, b), [a, b]);

  if (left.isLoading || right.isLoading) return <CircularProgress color="success" />;
  if (left.error || right.error) {
    const missing = 'Salt has no data of this minion, or you may not see it.';
    return (
      <Problems
        of={[failure(minions[0], left.error, missing), failure(minions[1], right.error, missing)]}
      />
    );
  }
  const hidden = minions.filter((_, index) => [left, right][index].pillarHidden);
  if (kind === 'pillar' && hidden.length > 0) {
    return (
      <PillarHidden>
        The pillar can’t be compared, because Salt doesn’t let you read that of{' '}
        {hidden.join(' and ')}.
      </PillarHidden>
    );
  }
  return (
    <DifferenceTable
      label={kind === 'grains' ? 'Grain' : 'Pillar'}
      rows={rows}
      minions={minions}
      hasOwnValues={kind === 'grains'}
    />
  );
};

const Highstates: React.FC<{ minions: Minions }> = ({ minions }) => {
  const left = useHighState(minions[0], true, false);
  const right = useHighState(minions[1], true, false);
  const [a, b] = [left.returnData, right.returnData];
  const states = useMemo(() => [statesOf(a), statesOf(b)], [a, b]);
  const rows = useMemo(() => compareStates(states[0], states[1]), [states]);

  if (left.isLoading || right.isLoading) return <CircularProgress color="success" />;
  if (left.error || right.error) {
    const missing = 'It has no highstate on record, or you may not see it.';
    return (
      <Problems
        of={[failure(minions[0], left.error, missing), failure(minions[1], right.error, missing)]}
      />
    );
  }
  return (
    <>
      <Problems
        of={minions.map((minion, index) =>
          states[index].length === 0 ? `${minion}: The highstate failed to run.` : null
        )}
      />
      <Typography variant="body2" sx={{ mb: 2 }}>
        {[left, right].map(({ alterTime }, index) => (
          <React.Fragment key={index}>
            {index > 0 && ' · '}
            <Link to={`/conformity/${encodeURIComponent(minions[index])}`}>{minions[index]}</Link>
            {`: ${formatTime(alterTime)}`}
          </React.Fragment>
        ))}
      </Typography>
      <DifferenceTable label="State" rows={rows} minions={minions} />
    </>
  );
};

/** Shows where the grains, the pillar and the last highstates of two minions differ. */
const CompareMinionsView: React.FC = () => {
  const [params, setParams] = useSearchParams();
  const minions: Minions = [params.get('a') ?? '', params.get('b') ?? ''];
  const [tab] = TABS.find(([key]) => key === params.get('tab')) ?? TABS[0];
  const update = (values: Record<string, string>) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      Object.entries(values).forEach(([name, value]) => {
        if (value) next.set(name, value);
        else next.delete(name);
      });
      return next;
    });

  const content = () => {
    if (!minions[0] || !minions[1]) return <Typography>Choose two minions.</Typography>;
    if (minions[0] === minions[1]) {
      return <Typography>That is the same minion twice. Choose another one.</Typography>;
    }
    const key = `${tab}/${minions.join('/')}`;
    return tab === 'highstate' ? (
      <Highstates key={key} minions={minions} />
    ) : (
      <Data key={key} kind={tab} minions={minions} />
    );
  };

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        Compare minions
      </Typography>
      <Paper sx={{ p: 2, mb: 2, display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        <MinionField label="First minion" value={minions[0]} onChange={(a) => update({ a })} />
        <Tooltip title="Swap">
          <IconButton
            aria-label="Swap the minions"
            onClick={() => update({ a: minions[1], b: minions[0] })}
          >
            <SwapHorizIcon />
          </IconButton>
        </Tooltip>
        <MinionField label="Second minion" value={minions[1]} onChange={(b) => update({ b })} />
      </Paper>
      <Paper sx={{ p: 2 }}>
        <Tabs
          aria-label="What to compare"
          value={tab}
          onChange={(_event, next: string) => update({ tab: next === TABS[0][0] ? '' : next })}
          sx={{ mb: 2 }}
        >
          {TABS.map(([key, label]) => (
            <Tab key={key} value={key} label={label} />
          ))}
        </Tabs>
        {content()}
      </Paper>
    </Box>
  );
};

export default CompareMinionsView;
