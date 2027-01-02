import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Run } from '../runs/useRuns.ts';

export interface WebhookInput {
  event: 'push' | 'tag';
  /** Limits the branches or tags, such as release/*. Empty means all. */
  pattern: string;
}

export interface Webhook extends WebhookInput {
  path: string;
  /** Only there right after it was made. */
  secret?: string;
}

/** Forgejo has the API of Gitea. */
export type GitServer = 'github' | 'gitlab' | 'gitea';

/** Where to mark the commits of a webhook with the results. */
export interface GitReport {
  server: GitServer;
  url: string;
  credential_id: number;
  /** Empty means agartha/ and the name of the job. */
  label: string;
}

/** Whether a report can be saved. */
export const reportValid = (report: GitReport | null) =>
  report === null || (report.url.trim().startsWith('https://') && report.credential_id > 0);

/** When to tell which channels about runs. */
export interface Notifications {
  notify: 'never' | 'failure' | 'always';
  channels: string[];
}

/** Whether a choice of notifications can be saved. */
export const notifyValid = ({ notify, channels }: Notifications) =>
  notify === 'never' || channels.length > 0;

export interface ScheduleInput extends Notifications {
  job_id: number;
  /** Minute, hour, day of the month, month and weekday, or empty to run once. */
  cron: string;
  run_at: string | null;
  /** Starts the job instead of a time. */
  webhook?: WebhookInput | null;
  report?: GitReport | null;
  /** Gives an existing webhook another address and secret. */
  new_secret?: boolean;
  time_zone: string;
  enabled: boolean;
  /** In minutes. */
  time_limit: number;
  /** Answers to the survey of the job. */
  answers: Record<string, unknown>;
}

export interface Schedule extends Omit<ScheduleInput, 'webhook' | 'new_secret'> {
  webhook?: Webhook | null;
  id: number;
  job_name: string;
  owner: string;
  own: boolean;
  next_run: string | null;
  last_run: Run | null;
}

export interface Channel {
  /** "@me" is the email address of the user's account. */
  name: string;
  type: 'email' | 'teams' | 'slack' | 'webhook';
}

const URL = '/api/v1/schedules';

export const useSchedules = () =>
  useQuery({
    queryKey: queryKeys.schedules.list(),
    queryFn: async ({ signal }) => (await apiClient.get<Schedule[]>(URL, { signal })).data,
    refetchInterval: 10_000,
  });

/** Runs a request that changes schedules, and loads them again. */
function useScheduleMutation<T, R>(request: (value: T) => Promise<R>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: request,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.schedules.all() }),
  });
}

/** Creates a schedule, or replaces the one with the given ID. */
export const useSaveSchedule = () =>
  useScheduleMutation(async ({ id, input }: { id?: number; input: ScheduleInput }) => {
    const { data } = await (id === undefined
      ? apiClient.post<Schedule>(URL, input)
      : apiClient.put<Schedule>(`${URL}/${id}`, input));
    return data;
  });

export const useEnableSchedule = () =>
  useScheduleMutation(({ id, enabled }: { id: number; enabled: boolean }) =>
    apiClient.put(`${URL}/${id}/enabled`, { enabled })
  );

export const useDeleteSchedule = () =>
  useScheduleMutation((id: number) => apiClient.delete(`${URL}/${id}`));

export const useRunSchedule = () =>
  useScheduleMutation((id: number) => apiClient.post(`${URL}/${id}/run`));

export const useChannels = () =>
  useQuery({
    queryKey: queryKeys.schedules.channels(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Channel[]>('/api/v1/notifications/channels', { signal })).data,
  });

/** Finds out whether the token can read the repository. */
export const useCheckReport = () =>
  useMutation({
    mutationFn: (report: GitReport) => apiClient.post(`${URL}/report/check`, report),
  });

export const useTestChannel = () =>
  useMutation({
    mutationFn: async (channel: string) => {
      await apiClient.post('/api/v1/notifications/test', { channel });
      return channel;
    },
  });
