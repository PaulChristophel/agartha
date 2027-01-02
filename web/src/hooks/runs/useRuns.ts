import { useQuery, useMutation, useQueryClient, useInfiniteQuery } from '@tanstack/react-query';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

import type { RunCommand } from 'src/sections/run/command.ts';

import type { JobDetails } from '../jid/useJobDetails.ts';
import type { StepAfter } from '../savedJobs/useSavedJobs.ts';

/** A stored playbook with everything that is chosen to run it. */
export interface PlaybookJob {
  playbook_id: number;
  /** 0 is the latest version at the time of the run. */
  version: number;
  place: 'minions' | 'master' | 'runner';
  tgt: string;
  tgtType: string;
  /** The inventory whose variables and groups the minions get, if it has some. */
  inventory_id?: number;
  /** The inventory groups that the minions belong to. */
  groups: string[];
  variables: Record<string, unknown>;
  tags: string;
  skipTags: string;
  /** An Ansible host pattern that narrows down the devices of a run from a runner. */
  limit?: string;
  check: boolean;
  /** Shows what changed in files. Checks always do that. */
  diff?: boolean;
  /** How many minions a run from the master works on at once. 0 is Ansible’s default. */
  forks?: number;
  /** How many times a run from the master gets the option -v. */
  verbosity?: number;
  /** Restarts the Salt minion through salt-ssh where it doesn’t answer. Not for a run from a runner. */
  restart_silent?: boolean;
  /** Lets a run from the master reach minions over SSH that don’t answer. */
  ssh_fallback?: boolean;
  /** One of the Ansible versions of the runner. Without it, the runner uses its default. */
  environment?: string;
  /** IDs of the credentials that Ansible gets. */
  credentials?: number[];
}

/** A minion that didn’t answer until it was restarted, or that Ansible reaches over SSH instead. */
export interface RecoveredMinion {
  minion: string;
  how: 'restart' | 'ssh';
  /** Why Ansible uses SSH, such as why the minion can’t be restarted. */
  message: string;
}

/** A job that the server started for a user. */
export interface Run {
  id: number;
  name: string;
  schedule_id: number | null;
  /**
   * Queued means that it waits for another run of its job or for its runner. The message tells which.
   * A starting run has a message while the server finds out whether Salt got its job.
   */
  state: 'queued' | 'starting' | 'running' | 'succeeded' | 'failed' | 'missed';
  /** Empty until Salt started the job. */
  jid: string;
  on_master: boolean;
  /** What ran, if the job was a playbook, with the survey answered. */
  playbook: PlaybookJob | null;
  /** Set for a module that ran on devices without a playbook. */
  ad_hoc?: AdHocCommand | null;
  minions: string[];
  problems: { minion: string; message: string }[];
  /** Minions that didn’t answer before a playbook, but that it runs on all the same. */
  recovered?: RecoveredMinion[];
  /** How a playbook went, host by host, once it finished. */
  hosts?: HostRecap[];
  message: string;
  notification_error: string;
  /** Why the commit of the webhook doesn’t show the result. */
  report_error?: string;
  created_at: string;
  finished_at: string | null;
  /** The steps of a rollout. Other jobs have none. */
  steps?: RunStep[];
  /** Set while a rollout needs an approval to go on. */
  waiting_since?: string | null;
  /** What a step of a rollout got from the playbooks of earlier steps. */
  received?: Record<string, unknown>;
  approvals?: { step: number; by: string; at: string }[];
  /** What a webhook told, if one started the run. */
  trigger?: Record<string, string> | null;
  /** The user whose rights the run has. */
  started_by?: string;
  /** Whether the caller may stop a rollout, and approve its steps unless they need someone else. */
  manageable?: boolean;
}

/** How far a step of a rollout is. One that is skipped won’t run any more. */
/** Ansible's recap of a playbook on one host. */
export interface HostRecap {
  host: string;
  /** Where Ansible ran for the host; empty on the master. */
  minion?: string;
  ok: number;
  changed: number;
  failures: number;
  unreachable: number;
  skipped: number;
  rescued: number;
  ignored: number;
}

export type RunStepState = Run['state'] | 'waiting' | 'approval' | 'skipped';

export interface RunStep {
  name: string;
  /** Empty if the step runs a playbook. */
  command: RunCommand;
  playbook: PlaybookJob | null;
  state: RunStepState;
  /** When it starts or asks for an approval, if its conditions are met. */
  due?: string | null;
  /** Since when it waits for an approval. */
  asked_at?: string | null;
  after?: StepAfter[] | null;
  any?: boolean;
  /** Minutes to wait after the steps before. */
  wait: number;
  /** Whether someone has to let it start. */
  approval?: boolean;
  /** Whether that has to be someone other than who started the rollout. */
  approval_by_other?: boolean;
  /** Whether the caller may do that. */
  approvable?: boolean;
  /** Minutes to wait for the approval; 0 or missing is 7 days. */
  approval_timeout?: number;
  time_limit: number;
  /** Missing until the step starts. */
  run: Run | null;
}

export const isActive = ({ state }: Run) =>
  state === 'queued' || state === 'starting' || state === 'running';

const URL = '/api/v1/runs';
const POLL_INTERVAL = 1_000;
// How long a connection test may take. Devices that are off take the longest.
const TEST_TIME = 10 * 60_000;

const pause = () =>
  new Promise((resolve) => {
    setTimeout(resolve, POLL_INTERVAL);
  });

/**
 * Runs a playbook, and waits until Salt has the job, it failed or it is queued. Copying the playbook and installing
 * what it needs can take minutes. The server goes on with it if the page is closed.
 */
export async function startRun(
  input:
    | { saved_job_id: number; answers?: Record<string, unknown> }
    | { name: string; playbook: PlaybookJob },
  wait = false
): Promise<Run> {
  return started((await apiClient.post<Run>(URL, input)).data, wait);
}

/** One Ansible module to run on the devices of an inventory from its runner. */
export interface AdHocCommand {
  inventory_id: number;
  module: string;
  /** Free-form text for modules such as shell, or key=value pairs. */
  args: string;
  limit?: string;
  become?: boolean;
  check?: boolean;
  forks?: number;
  verbosity?: number;
  environment?: string;
  credentials: number[];
}

/** Runs an ad hoc command, and waits until Salt has the job or it failed. */
export async function startAdHoc(command: AdHocCommand): Promise<Run> {
  return started((await apiClient.post<Run>(`${URL}/adhoc`, command)).data);
}

/**
 * Waits until Salt has the job of a run, or it failed. Salt runs some commands only while the server
 * waits for them. Those never have a job ID, so this waits for their end. A run that takes long to
 * start, and tells why, is returned right away unless the caller wants to wait.
 */
async function started(first: Run, wait = false): Promise<Run> {
  let run = first;
  while (
    (run.state === 'starting' && (wait || !run.message)) ||
    (run.state === 'running' && !run.jid && !run.steps?.length)
  ) {
    await pause();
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

/** Signs in to the devices of an inventory from its runner, and returns what the runner answered. */
export async function testDevices(inventory: number, credentials: number[]): Promise<unknown> {
  const input = { inventory_id: inventory, credentials };
  const run = await started((await apiClient.post<Run>(`${URL}/test`, input)).data, true);
  if (!run.jid) {
    throw new Error(
      [run.message, ...run.problems.map(({ message }) => message)].filter(Boolean).join(' ') ||
        'The test did not start.'
    );
  }
  const deadline = Date.now() + TEST_TIME;
  while (Date.now() < deadline) {
    await pause();
    try {
      const { data } = await apiClient.get<JobDetails>(`/api/v1/jobs/${run.jid}`);
      if (data.returns.length > 0) return data.returns[0].return;
    } catch (error) {
      // Salt may not have stored the job yet.
      const status = isApiError(error) ? error.status : null;
      if (status !== null && status < 500 && status !== 404) throw error;
    }
  }
  throw new Error(`The runner takes long. Job ${run.jid} shows the result once it’s there.`);
}

/** Stops a run on a runner, as stopOnMaster does on the master. */
export async function stopOnRunner(runner: string, run: string): Promise<boolean> {
  const { data } = await apiClient.post<{ stopping: boolean }>(
    `${URL}/runner/${encodeURIComponent(runner)}/${encodeURIComponent(run)}/stop`
  );
  return data.stopping;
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

/** Keeps the remaining steps of a rollout from starting, or a queued run. */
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

/** Runs that wait for their turn and that the user can cancel. */
export const useQueuedRuns = () =>
  useQuery({
    queryKey: queryKeys.runs.queued(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Run[]>(URL, { params: { queued: true }, signal })).data,
    refetchInterval: 10_000,
  });

/** The latest runs that the user started. */
export const useMyRuns = () =>
  useQuery({
    queryKey: queryKeys.runs.mine(),
    queryFn: async ({ signal }) => (await apiClient.get<Run[]>(URL, { signal })).data,
    refetchInterval: 60_000,
  });

// How many runs the server lists at once.
const LISTED = 50;

/** Lists the latest runs, and older ones when asked. */
const useRunHistory = (queryKey: readonly unknown[], filter: Record<string, number>) =>
  useInfiniteQuery({
    queryKey,
    queryFn: async ({ signal, pageParam: before }) =>
      (await apiClient.get<Run[]>(URL, { params: { ...filter, before }, signal })).data,
    initialPageParam: undefined as number | undefined,
    // The ID rather than a page number, so that new runs don't move the older ones.
    getNextPageParam: (last) => (last.length < LISTED ? undefined : last[last.length - 1].id),
    // Each refresh loads everything that is shown.
    refetchInterval: ({ state }) => 10_000 * Math.max(1, state.data?.pages.length ?? 1),
  });

export type RunHistory = ReturnType<typeof useRunHistory>;

/** The runs of a saved job, of everyone who shares it. */
export const useSavedJobRuns = (job: number) =>
  useRunHistory(queryKeys.runs.ofJob(job), { saved_job_id: job });

export const useScheduleRuns = (schedule: number) =>
  useRunHistory(queryKeys.schedules.runs(schedule), { schedule_id: schedule });
