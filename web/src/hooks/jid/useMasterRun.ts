import { useQuery } from '@tanstack/react-query';

import { masterRunOf } from 'src/utils/playbookOutput.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

interface StoredEvent {
  data: unknown;
  alter_time: string;
}

async function lastEvent(tag: string, signal: AbortSignal): Promise<StoredEvent | null> {
  try {
    const { data } = await apiClient.get<{ results: StoredEvent[] }>('/api/v1/salt_event/', {
      params: { tag, load_data: true, per_page: 1 },
      signal,
    });
    return data.results[0] ?? null;
  } catch (error) {
    if (isApiError(error) && error.status === 404) return null;
    throw error;
  }
}

export interface StartedRun {
  id: string;
  version: string;
  run?: string;
  startedAt: string;
}

/** Finds the playbook that a job runs on the master. Salt only stores such jobs when they finish. */
export function useMasterRun(jid: string, enabled: boolean, justStarted: boolean) {
  return useQuery({
    queryKey: queryKeys.jobs.masterRun(jid),
    queryFn: async ({ signal }): Promise<StartedRun | null> => {
      const event = await lastEvent(`salt/run/${jid}/new`, signal);
      const run = masterRunOf(event?.data);
      return run && event
        ? { id: run.id, version: run.version, run: run.run, startedAt: event.alter_time }
        : null;
    },
    // Tags can hold wildcards.
    enabled: enabled && /^\d+$/.test(jid),
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: ({ state }) =>
      justStarted && !state.data && !state.error && state.dataUpdateCount < 20 ? 2_000 : false,
  });
}

export interface Progress {
  tasks: number;
  lines: string[];
  at: string;
}

/** Follows what a playbook on the master or a runner does, or reads what it did last. */
export function usePlaybookProgress(run: string | undefined, running: boolean) {
  return useQuery({
    queryKey: queryKeys.jobs.progress(run ?? ''),
    queryFn: async ({ signal }): Promise<Progress | null> => {
      const event = await lastEvent(`agartha/playbook/${run}`, signal);
      const sent = (event?.data ?? {}) as Partial<Progress> & { data?: Partial<Progress> };
      // Events of minions, such as runners, hold what was sent one level deeper.
      const { tasks, lines } = sent.data ?? sent;
      return event && Array.isArray(lines)
        ? { tasks: Number(tasks) || 0, lines: lines.map(String), at: event.alter_time }
        : null;
    },
    enabled: Boolean(run),
    refetchInterval: running ? 3_000 : false,
  });
}
