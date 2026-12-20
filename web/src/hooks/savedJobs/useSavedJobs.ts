import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { RunCommand } from 'src/sections/run/command.ts';
import type { SurveyQuestion } from 'src/sections/survey/survey.ts';

import type { PlaybookJob } from '../runs/useRuns.ts';

export interface SavedJobInput {
  name: string;
  description: string;
  /** Empty if the job runs a playbook. */
  command: RunCommand;
  playbook: PlaybookJob | null;
  /** Questions that the job asks when it runs. */
  survey: SurveyQuestion[];
  shared: boolean;
}

export interface SavedJob extends SavedJobInput {
  id: number;
  owner: string;
  editable: boolean;
  created_at: string;
  updated_at: string;
}

const URL = '/api/v1/saved_jobs';

export const useSavedJobs = (enabled = true) =>
  useQuery({
    enabled,
    queryKey: queryKeys.savedJobs.all(),
    queryFn: async ({ signal }) => (await apiClient.get<SavedJob[]>(URL, { signal })).data,
  });

/** Creates a job, or replaces the one with the given ID. */
export function useSaveJob() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, input }: { id?: number; input: SavedJobInput }) =>
      (id === undefined
        ? await apiClient.post<SavedJob>(URL, input)
        : await apiClient.put<SavedJob>(`${URL}/${id}`, input)
      ).data,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.savedJobs.all() }),
  });
}

export function useDeleteSavedJob() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.savedJobs.all() }),
  });
}
