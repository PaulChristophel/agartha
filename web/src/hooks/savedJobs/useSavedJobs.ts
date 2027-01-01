import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { RunCommand } from 'src/sections/run/command.ts';
import type { Answers, SurveyQuestion } from 'src/sections/survey/survey.ts';

import type { Sharing } from '../teams/useTeams.ts';
import type { PlaybookJob } from '../runs/useRuns.ts';
import type { Notifications } from '../schedules/useSchedules.ts';

/** A condition of a step: the result of an earlier one, counted from 0. */
export interface StepAfter {
  step: number;
  when: 'success' | 'failure' | 'always';
}

/** A step of a rollout. */
export interface RolloutStep {
  job_id: number;
  /** Answers for the survey of the job. */
  answers: Answers;
  /** Replaces the target of the job, if it isn’t empty. */
  tgt: string;
  tgtType: string;
  /**
   * What the step waits for. Without a list, the step before has to succeed on all minions. With an
   * empty one, the step starts together with the rollout.
   */
  after?: StepAfter[] | null;
  /** Whether one of the conditions is enough. */
  any?: boolean;
  /** Minutes between the end of the steps before and this one. */
  wait: number;
  /** Whether someone has to let the step start. */
  approval?: boolean;
  /** Whether that has to be someone other than who started the rollout. */
  approval_by_other?: boolean;
  /** Minutes to wait for that before the step counts as failed. 0 or missing is 7 days. */
  approval_timeout?: number;
  /** Minutes that the step may take. */
  time_limit: number;
}

/** What happens to a new run of a job while another one hasn’t finished. */
export type Overlap = 'allow' | 'refuse' | 'queue';

/** The notifications are for runs that someone starts by hand or with an API token. */
export interface SavedJobInput extends Sharing, Partial<Notifications> {
  overlap?: Overlap;
  name: string;
  description: string;
  /** Empty if the job runs a playbook. */
  command: RunCommand;
  playbook: PlaybookJob | null;
  /** The steps of a rollout. Other jobs have none. */
  steps?: RolloutStep[];
  /** Questions that the job asks when it runs. */
  survey: SurveyQuestion[];
}

export interface SavedJob extends SavedJobInput {
  id: number;
  owner: string;
  editable: boolean;
  /** Whether the user may delete and share it. */
  manageable: boolean;
  /** Who changed what it runs, if that wasn’t the owner. */
  edited_by: string;
  created_at: string;
  updated_at: string;
}

/**
 * Whether the server has to start a job, because it follows the job afterwards or may have to queue
 * it. Salt gets other commands right away.
 */
export const startsOnServer = ({
  playbook,
  steps,
  notify = 'never',
  overlap = 'allow',
}: SavedJob) =>
  Boolean(playbook) || Boolean(steps?.length) || notify !== 'never' || overlap !== 'allow';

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
