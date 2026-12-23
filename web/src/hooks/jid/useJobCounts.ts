import { useQuery, keepPreviousData } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface JobCounts {
  successful: number;
  failed: number;
  /** Null if it isn't known which minions the job was sent to. */
  pending: number | null;
}

/**
 * Counts the results of the jobs on a page. They are loaded apart from the list, which can then
 * show earlier, and also without them if counting fails.
 */
export default function useJobCounts(jids: string[]): Record<string, JobCounts> | undefined {
  return useQuery({
    queryKey: queryKeys.jobs.counts(jids),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<Record<string, JobCounts>>('/api/v1/jobs/counts', {
          params: { jid: jids.join(',') },
          signal,
        })
      ).data,
    enabled: jids.length > 0,
    staleTime: 0,
    // Counts belong to a job ID, so those of the last page are never wrong for this one.
    placeholderData: keepPreviousData,
  }).data;
}
