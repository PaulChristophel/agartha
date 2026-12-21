import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

import type { RunCommand } from 'src/sections/run/command.ts';

/** A stored playbook with everything that is chosen to run it. */
export interface PlaybookJob {
  playbook_id: number;
  /** 0 is the latest version at the time of the run. */
  version: number;
  place: 'minions' | 'master';
  tgt: string;
  tgtType: string;
  /** The inventory groups that the minions belong to. */
  groups: string[];
  variables: Record<string, unknown>;
  tags: string;
  skipTags: string;
  check: boolean;
  /** Shows what changed in files. Checks always do that. */
  diff?: boolean;
  /** How many minions a run from the master works on at once. 0 is Ansible’s default. */
  forks?: number;
  /** How many times a run from the master gets the option -v. */
  verbosity?: number;
  /** IDs of the credentials that Ansible gets. */
  credentials?: number[];
}

/** A job that the server started for a user. */
export interface Run {
  id: number;
  name: string;
  schedule_id: number | null;
  state: 'starting' | 'running' | 'succeeded' | 'failed' | 'missed';
  /** Empty until Salt started the job. */
  jid: string;
  on_master: boolean;
  /** What ran, if the job was a playbook, with the survey answered. */
  playbook: PlaybookJob | null;
  minions: string[];
  problems: { minion: string; message: string }[];
  message: string;
  notification_error: string;
  created_at: string;
  finished_at: string | null;
  /** The steps of a rollout. Other jobs have none. */
  steps?: RunStep[];
  /** Set while a rollout needs an approval to go on. */
  waiting_since?: string | null;
  approvals?: { step: number; by: string; at: string }[];
  /** What a webhook told, if one started the run. */
  trigger?: Record<string, string> | null;
  /** The user whose rights the run has. */
  started_by?: string;
  /** Whether the caller may approve the steps of a rollout and stop it. */
  manageable?: boolean;
}

export interface RunStep {
  name: string;
  /** Empty if the step runs a playbook. */
  command: RunCommand;
  playbook: PlaybookJob | null;
  /** Minutes to wait after the step before. */
  wait: number;
  /** Whether someone has to let it start. */
  approval?: boolean;
  time_limit: number;
  /** Missing until the step starts. */
  run: Run | null;
}

export const isActive = ({ state }: Run) => state === 'starting' || state === 'running';

const URL = '/api/v1/runs';
const POLL_INTERVAL = 1_000;

/**
 * Runs a playbook, and waits until Salt has the job or it failed. Copying the playbook and installing
 * what it needs can take minutes. The server goes on with it if the page is closed.
 */
export async function startRun(
  input:
    | { saved_job_id: number; answers?: Record<string, unknown> }
    | { name: string; playbook: PlaybookJob }
): Promise<Run> {
  let { data: run } = await apiClient.post<Run>(URL, input);
  while (run.state === 'starting') {
    await new Promise((resolve) => {
      setTimeout(resolve, POLL_INTERVAL);
    });
    try {
      ({ data: run } = await apiClient.get<Run>(`${URL}/${run.id}`));
    } catch (error) {
      // The server can be briefly unavailable.
      const status = isApiError(error) ? error.status : null;
      if (status !== null && status < 500) throw error;
    }
  }
  return run;
}

/** Finds the run that started a Salt job, if Agartha started it for the caller. */
export async function findRun(jid: string): Promise<Run | null> {
  const { data } = await apiClient.get<Run[]>(URL, { params: { jid } });
  return data[0] ?? null;
}

/** Stops a run on the master. Returns false if the master doesn’t run it, such as when it ended. */
export async function stopOnMaster(run: string): Promise<boolean> {
  const { data } = await apiClient.post<{ stopping: boolean }>(
    `${URL}/master/${encodeURIComponent(run)}/stop`
  );
  return data.stopping;
}

/** Follows a run and, for a rollout, its steps. */
export const useRun = (id: string) =>
  useQuery({
    queryKey: queryKeys.runs.detail(id),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Run>(`${URL}/${encodeURIComponent(id)}`, { signal })).data,
    refetchInterval: ({ state: { data } }) => (!data || isActive(data) ? 3_000 : false),
  });

/** Keeps the remaining steps of a rollout from starting. */
export function useStopRollout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.post(`${URL}/${id}/stop`),
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.runs.all() }),
  });
}

/** Lets a rollout start a step, counted from 0. */
export function useApproveStep() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, step }: { id: number; step: number }) =>
      apiClient.post(`${URL}/${id}/approve`, { step }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.runs.all() }),
  });
}

/** Rollouts of anyone that wait for an approval that the user can give. */
export const useWaitingRuns = () =>
  useQuery({
    queryKey: queryKeys.runs.waiting(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Run[]>(URL, { params: { waiting: true }, signal })).data,
    refetchInterval: 30_000,
  });

/** The latest runs of a saved job, of everyone who shares it. */
export const useSavedJobRuns = (job: number) =>
  useQuery({
    queryKey: queryKeys.runs.ofJob(job),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Run[]>(URL, { params: { saved_job_id: job }, signal })).data,
    refetchInterval: 10_000,
  });

export const useScheduleRuns = (schedule: number) =>
  useQuery({
    queryKey: queryKeys.schedules.runs(schedule),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Run[]>(URL, { params: { schedule_id: schedule }, signal })).data,
    refetchInterval: 10_000,
  });
