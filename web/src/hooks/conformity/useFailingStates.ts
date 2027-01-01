import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface FailingState {
  state: string;
  state_id: string;
  sls: string;
  minions: number;
  /** The first of these minions. */
  examples: string[];
}

export const useFailingStates = (enabled: boolean) =>
  useQuery({
    enabled,
    queryKey: queryKeys.conformity.failingStates(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<FailingState[]>('/api/v1/conformity/failing_states', { signal })).data,
    staleTime: 5 * 60_000,
  });

/** All minions on which a state fails. */
export const useFailingStateMinions = ({ state, state_id, sls }: FailingState) =>
  useQuery({
    queryKey: queryKeys.conformity.failingStateMinions({ state, state_id, sls }),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<string[]>('/api/v1/conformity/failing_states/minions', {
          params: { state, state_id, sls },
          signal,
        })
      ).data,
  });
