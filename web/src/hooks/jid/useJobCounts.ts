import { useQuery, keepPreviousData } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface JobCounts {
  successful: number;
  failed: number;
  /** Null if it isn't known which minions the job was sent to. */
  pending: number | null;
}

type Counts = Record<string, JobCounts>;

/** The most jobs that the API counts at once. */
const MAX_JOBS = 200;

const fetchCounts = async (jids: string[], signal?: AbortSignal) =>
  (
    await apiClient.get<Counts>('/api/v1/jobs/counts', {
      params: { jid: jids.join(',') },
      signal,
    })
  ).data;

export async function fetchAllCounts(jids: string[]): Promise<Counts> {
  const counts: Counts = {};
  for (let start = 0; start < jids.length; start += MAX_JOBS) {
    Object.assign(counts, await fetchCounts(jids.slice(start, start + MAX_JOBS)));
  }
  return counts;
}

/**
 * Counts the results of the jobs on a page. They are loaded apart from the list, which can then
 * show earlier, and also without them if counting fails. They are counted again whenever the list
 * was loaded.
 */
export default function useJobCounts(jids: string[], listedAt: number): Counts | undefined {
  return useQuery({
    queryKey: queryKeys.jobs.counts(jids, listedAt),
    queryFn: ({ signal }) => fetchCounts(jids, signal),
    // While the next page loads, the rows are still those of the last one, without a time.
    enabled: jids.length > 0 && listedAt > 0,
    // The next time has a key of its own.
    staleTime: Infinity,
    gcTime: 60_000,
    // Counts belong to a job ID, so those of the last page are never wrong for this one.
    placeholderData: keepPreviousData,
  }).data;
}
