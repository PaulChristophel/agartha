import type { ChipProps } from '@mui/material/Chip';

import type { ConformityStatus } from 'src/hooks/conformity/useConformities.ts';

import { isDict } from 'src/utils/saltOutput.ts';

/** What a state returned. */
export interface State {
  /** Null when the state only says what it would change. */
  result: boolean | null;
  changes?: unknown;
  __run_num__?: number;
  [field: string]: unknown;
}

export interface StateEntry {
  key: string;
  state: State;
}

const hasChanges = ({ changes }: State) =>
  Boolean(changes) && (!isDict(changes) || Object.keys(changes).length > 0);

/** Like on the conformity page, changed and unchanged leave out the states that failed. */
export const FILTERS = {
  succeeded: { label: 'Succeeded', matches: (state: State) => state.result === true },
  failed: { label: 'Failed', matches: (state: State) => state.result === false },
  changed: {
    label: 'Changed',
    matches: (state: State) => state.result === true && hasChanges(state),
  },
  unchanged: {
    label: 'Unchanged',
    matches: (state: State) => state.result === true && !hasChanges(state),
  },
  pending: { label: 'Would change', matches: (state: State) => state.result === null },
};

export type Filter = keyof typeof FILTERS;

export const FILTER_NAMES = Object.keys(FILTERS) as Filter[];

/** The states of a highstate in the order that they ran. Empty when it failed to run. */
export function statesOf(returned: unknown): StateEntry[] {
  if (!isDict(returned)) return [];
  const order = ({ state }: StateEntry) =>
    typeof state.__run_num__ === 'number' ? state.__run_num__ : Number.MAX_SAFE_INTEGER;
  return Object.entries(returned)
    .filter(([, state]) => isDict(state))
    .map(([key, state]) => ({ key, state: state as unknown as State }))
    .sort((a, b) => order(a) - order(b));
}

export function statusOf(states: StateEntry[]): ConformityStatus {
  if (states.length === 0) return 'failed_to_run';
  return states.some(({ state }) => FILTERS.failed.matches(state))
    ? 'non_conforming'
    : 'conforming';
}

/** The ID of a state, from a key such as cmd_|-Update certificates_|-update-ca-certificates_|-run. */
export const stateID = (key: string) => key.split('_|-')[1]?.replaceAll('|-', '').trim() || key;

export function resultOf(state: State): { label: string; color: ChipProps['color'] } {
  if (FILTERS.failed.matches(state)) return { label: 'Failed', color: 'error' };
  if (FILTERS.pending.matches(state)) return { label: 'Would change', color: 'warning' };
  if (hasChanges(state)) return { label: 'Changed', color: 'info' };
  return { label: 'Succeeded', color: 'success' };
}
