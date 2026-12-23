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
