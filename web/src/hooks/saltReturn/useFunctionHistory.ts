import { useQuery, keepPreviousData } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface FunctionDay {
  day: string;
  succeeded: number;
  failed: number;
}

export interface FunctionCount {
  fun: string;
  succeeded: number;
  failed: number;
  /** These two are for as many days right before. */
  succeeded_before: number;
  failed_before: number;
}

export interface FunctionHistory {
  /** The first day with counts. */
  since: string | null;
  /** Only the chosen functions, and only days with returns. */
  days: FunctionDay[];
  /** All functions, whichever are chosen. */
  functions: FunctionCount[];
}

/** Counts the returns of functions per day. A name such as runner.* stands for all that start so. */
export const useFunctionHistory = (days: number, functions: string[]) =>
  useQuery({
    queryKey: queryKeys.saltReturns.history(days, functions),
    queryFn: async ({ signal }) => {
      const params = new URLSearchParams({ days: String(days) });
      functions.forEach((fun) => params.append('fun', fun));
      return (
        await apiClient.get<FunctionHistory>('/api/v1/salt_return/history', { params, signal })
      ).data;
    },
    placeholderData: keepPreviousData,
  });
