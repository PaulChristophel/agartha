import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { ConformityStatus } from './useConformities.ts';

/** The totals at the last refresh of a day. */
export interface ConformityDay extends Record<ConformityStatus, number> {
  day: string;
  total: number;
}

export const useConformityHistory = () =>
  useQuery({
    queryKey: queryKeys.conformity.history(),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<ConformityDay[]>('/api/v1/conformity/history', {
          params: { days: 90 },
          signal,
        })
      ).data,
  });
