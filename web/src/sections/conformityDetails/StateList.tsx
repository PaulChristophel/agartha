import React from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Accordion from '@mui/material/Accordion';
import Typography from '@mui/material/Typography';
import ToggleButton from '@mui/material/ToggleButton';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import { formatState } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

import RunStateButton from '../run/RunStateButton.tsx';
import {
  FILTERS,
  stateID,
  resultOf,
  type Filter,
  FILTER_NAMES,
  type StateEntry,
} from './states.ts';

interface StateListProps {
  states: StateEntry[];
  /** Without a filter, the list shows all states. */
  filter?: Filter;
  onFilter: (filter?: Filter) => void;
  /** The minion that failed states can run on again. */
  minion?: string;
}

/** The states of a highstate, with their counts as filters. */
const StateList: React.FC<StateListProps> = ({ states, filter, onFilter, minion }) => {
  if (states.length === 0) {
    return <Alert severity="error">The highstate failed to run, so it returned no states.</Alert>;
  }

  const shown = filter ? states.filter(({ state }) => FILTERS[filter].matches(state)) : states;
  const count = (name: Filter) => states.filter(({ state }) => FILTERS[name].matches(state)).length;

  return (
    <Stack spacing={2}>
      <ToggleButtonGroup
        exclusive
        size="small"
        aria-label="Show states"
        value={filter ?? 'all'}
        // Choosing the chosen filter again shows all states.
        onChange={(_event, name: Filter | 'all' | null) =>
          onFilter(name === 'all' || name === null ? undefined : name)
        }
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
                  <Chip size="small" variant="outlined" label={result.label} color={result.color} />
                </Box>
              </AccordionSummary>
              <AccordionDetails>
                {minion && state.result === false && (
                  <Box sx={{ mb: 1 }}>
                    <RunStateButton minions={[minion]} stateID={state.__id__} sls={state.__sls__} />
                  </Box>
                )}
                <SaltOutput output={formatState(key, { ...state })} data={state} />
              </AccordionDetails>
            </Accordion>
          );
        })}
      </Box>
    </Stack>
  );
};

export default StateList;
