import React, { useMemo } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Accordion from '@mui/material/Accordion';
import Typography from '@mui/material/Typography';
import ToggleButton from '@mui/material/ToggleButton';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import useHighState from 'src/hooks/highState/useHighState.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatState, formatMinion } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import DetailsPage from 'src/components/DetailsPage.tsx';

import { STATUSES } from '../conformity/status.ts';
import {
  FILTERS,
  stateID,
  resultOf,
  statesOf,
  statusOf,
  type Filter,
  FILTER_NAMES,
} from './states.ts';

const ConformityDetailsPage: React.FC = () => {
  const { id = '' } = useParams();
  const [params, setParams] = useSearchParams();
  const { alterTime, fun, returnJid, returnData, isLoading, error } = useHighState(id, true, false);

  const states = useMemo(() => statesOf(returnData), [returnData]);
  const filter = FILTER_NAMES.find((name) => name === params.get('filter'));
  const shown = filter ? states.filter(({ state }) => FILTERS[filter].matches(state)) : states;
  const count = (name: Filter) => states.filter(({ state }) => FILTERS[name].matches(state)).length;
  const status = STATUSES[statusOf(states)];
  const minion = <Link to={`/minion/${encodeURIComponent(id)}`}>{id}</Link>;

  const showOnly = (name: Filter | 'all') =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      if (name === 'all') next.delete('filter');
      else next.set('filter', name);
      return next;
    });

  return (
    <DetailsPage
      title="Conformity details"
      isLoading={isLoading}
      error={error}
      missing={<>{minion} has no highstate on record.</>}
      details={[
        ['Minion', minion],
        ['Job ID', <Link to={`/job/${encodeURIComponent(returnJid)}`}>{returnJid}</Link>],
        ['Function', <Link to={`/returns/?fun=${encodeURIComponent(fun)}`}>{fun}</Link>],
        ['Status', <Chip variant="outlined" label={status.label} color={status.color} />],
        ['Returned', formatTime(alterTime)],
      ]}
    >
      {states.length === 0 ? (
        <>
          <Alert severity="error">The highstate failed to run, so it returned no states.</Alert>
          <SaltOutput output={formatMinion(id, returnData, true)} data={returnData} />
        </>
      ) : (
        <>
          <ToggleButtonGroup
            exclusive
            size="small"
            aria-label="Show states"
            value={filter ?? 'all'}
            // Choosing the chosen filter again shows all states.
            onChange={(_event, name: Filter | 'all' | null) => showOnly(name ?? 'all')}
            sx={{ flexWrap: 'wrap', alignSelf: 'flex-start' }}
          >
            <ToggleButton value="all">All: {states.length}</ToggleButton>
            {FILTER_NAMES.filter((name) => name !== 'pending' || count(name) > 0).map((name) => (
              <ToggleButton key={name} value={name}>
                {FILTERS[name].label}: {count(name)}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
          {shown.length === 0 && (
            <Typography sx={{ color: 'text.secondary' }}>No states match.</Typography>
          )}
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
            {shown.map(({ key, state }) => {
              const result = resultOf(state);
              return (
                <Accordion
                  key={key}
                  disableGutters
                  // Highstates can have hundreds of states, so only open ones are formatted.
                  slotProps={{ transition: { unmountOnExit: true } }}
                >
                  <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, width: '100%' }}>
                      <Typography
                        sx={{ fontFamily: 'monospace', flexGrow: 1, overflowWrap: 'anywhere' }}
                      >
                        {stateID(key)}
                      </Typography>
                      {typeof state.__run_num__ === 'number' && (
                        <Chip size="small" variant="outlined" label={`Run: ${state.__run_num__}`} />
                      )}
                      <Chip
                        size="small"
                        variant="outlined"
                        label={result.label}
                        color={result.color}
                      />
                    </Box>
                  </AccordionSummary>
                  <AccordionDetails>
                    <SaltOutput output={formatState(key, { ...state })} data={state} />
                  </AccordionDetails>
                </Accordion>
              );
            })}
          </Box>
        </>
      )}
    </DetailsPage>
  );
};

export default ConformityDetailsPage;
