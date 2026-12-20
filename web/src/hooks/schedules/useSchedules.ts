import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Run } from '../runs/useRuns.ts';

export interface ScheduleInput {
  job_id: number;
  /** Minute, hour, day of the month, month and weekday, or empty to run once. */
  cron: string;
  run_at: string | null;
  time_zone: string;
  enabled: boolean;
  /** In minutes. */
  time_limit: number;
  notify: 'never' | 'failure' | 'always';
  channels: string[];
  /** Answers to the survey of the job. */
  answers: Record<string, unknown>;
}

export interface Schedule extends ScheduleInput {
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
function useScheduleMutation<T>(request: (value: T) => Promise<unknown>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: request,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.schedules.all() }),
  });
}

/** Creates a schedule, or replaces the one with the given ID. */
export const useSaveSchedule = () =>
  useScheduleMutation(({ id, input }: { id?: number; input: ScheduleInput }) =>
    id === undefined ? apiClient.post(URL, input) : apiClient.put(`${URL}/${id}`, input)
  );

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

export const useTestChannel = () =>
  useMutation({
    mutationFn: async (channel: string) => {
      await apiClient.post('/api/v1/notifications/test', { channel });
      return channel;
    },
  });
