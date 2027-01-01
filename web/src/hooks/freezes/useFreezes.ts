import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** A change freeze is a single time, or comes back with cron and duration. */
export interface FreezeInput {
  name: string;
  reason: string;
  enabled: boolean;
  starts_at: string | null;
  ends_at: string | null;
  /** Empty for a single freeze. */
  cron: string;
  /** Minutes. */
  duration: number;
  time_zone: string;
  /** Whether runs don’t start at all rather than wait for the end. */
  skip: boolean;
  /** Saved jobs that go on as usual. Only superusers see them. */
  exempt_jobs: number[];
}

export interface Freeze extends FreezeInput {
  id: number;
  active: boolean;
  active_until: string | null;
  next_start: string | null;
}

const URL = '/api/v1/freezes';

export const useFreezes = () =>
  useQuery({
    queryKey: queryKeys.freezes.all(),
    queryFn: async ({ signal }) => (await apiClient.get<Freeze[]>(URL, { signal })).data,
    // Freezes begin and end while a page is open.
    refetchInterval: 60_000,
  });

/** All saved jobs by name, for superusers. */
export const useAllJobs = () =>
  useQuery({
    queryKey: queryKeys.freezes.jobs(),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<{ id: number; name: string; owner: string }[]>(`${URL}/jobs`, {
          signal,
        })
      ).data,
  });

export function useSaveFreeze() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, input }: { id?: number; input: FreezeInput }) =>
      (id === undefined
        ? await apiClient.post<Freeze>(URL, input)
        : await apiClient.put<Freeze>(`${URL}/${id}`, input)
      ).data,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.freezes.all() }),
  });
}

export function useDeleteFreeze() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.freezes.all() }),
  });
}
