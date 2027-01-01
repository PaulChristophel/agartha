import { useState, useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

import { jobOutputQuery } from './useJobOutput.ts';

export interface JobReturn {
  id: string;
  jid: string;
  fun: string;
  success: boolean;
  alter_time: string | null;
  /** Only there if it is the only return of the job. useJobOutput loads the others. */
  return: unknown;
  /** Whether the return holds pillar that Salt doesn't let the user read. */
  pillar_hidden?: boolean;
}

export interface JobDetails {
  jid: string;
  load: unknown;
  returns: JobReturn[];
  /** The minions that the job was sent to, if known. */
  targets: string[] | null;
  targeted_count: number | null;
  returned_count: number;
  successful_count: number;
  failed_count: number;
  pending_count: number | null;
  started_at: string | null;
  last_return_at: string | null;
  /** Whether the job ran through salt-ssh. */
  salt_ssh?: boolean;
  /** Who started a job of salt-ssh in Agartha. Salt only knows who the master runs as. */
  started_by?: string;
}

// How long the page waits for a job that is still running.
const TIME_LIMIT = 24 * 60 * 60_000;

/** Refreshes often at first, and then slowly while minions still have to answer. */
function intervalFor(recent: boolean, job?: JobDetails): number | false {
  if (recent) return 5_000;
  const started = job?.started_at ? new Date(job.started_at).getTime() : 0;
  return job?.pending_count && Date.now() - started < TIME_LIMIT ? 30_000 : false;
}

/** Salt records jobs that run on the master when they finish, so those are waited for longer. */
export default function useJobDetails(jid: string, submittedAt?: number, onMaster = false) {
  const client = useQueryClient();
  const [recent, setRecent] = useState(true);
  useEffect(() => {
    setRecent(true);
    const timer = window.setTimeout(() => setRecent(false), 120_000);
    return () => window.clearTimeout(timer);
  }, [jid]);

  const query = useQuery({
    queryKey: queryKeys.jobs.detail(jid),
    queryFn: async ({ signal }) => {
      const response = await apiClient.get<JobDetails>(`/api/v1/jobs/${encodeURIComponent(jid)}`, {
        params: { load_output: false },
        signal,
      });
      const job = response.data;
      // Playbooks on the master or a runner have one return, which tells what they are and did.
      if (job.returns?.length !== 1) return job;
      const [row] = job.returns;
      const output = await client.fetchQuery(jobOutputQuery(jid, row, 'return'));
      return { ...job, returns: [{ ...row, return: output }] };
    },
    enabled: Boolean(jid),
    staleTime: 5_000,
    refetchOnWindowFocus: false,
    refetchIntervalInBackground: false,
    refetchInterval: ({ state }) => (state.error ? false : intervalFor(recent, state.data)),
    retry: (count, error) =>
      Boolean(
        submittedAt &&
        Date.now() - submittedAt < (onMaster ? TIME_LIMIT : 30_000) &&
        (onMaster || count < 5) &&
        isApiError(error) &&
        error.status === 404
      ),
    retryDelay: 3_000,
  });

  return { ...query, refreshInterval: query.error ? false : intervalFor(recent, query.data) };
}
