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
 * show earlier, and also without them if counting fails. They are counted again whenever the list
 * was loaded.
 */
export default function useJobCounts(
  jids: string[],
  listedAt: number
): Record<string, JobCounts> | undefined {
  return useQuery({
    queryKey: queryKeys.jobs.counts(jids, listedAt),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<Record<string, JobCounts>>('/api/v1/jobs/counts', {
          params: { jid: jids.join(',') },
          signal,
        })
      ).data,
    // While the next page loads, the rows are still those of the last one, without a time.
    enabled: jids.length > 0 && listedAt > 0,
    // The next time has a key of its own.
    staleTime: Infinity,
    gcTime: 60_000,
    // Counts belong to a job ID, so those of the last page are never wrong for this one.
    placeholderData: keepPreviousData,
  }).data;
}
