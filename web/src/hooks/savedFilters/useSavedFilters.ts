import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

/** The pages whose filters can be saved. */
export type FilterPage = 'jobs' | 'returns' | 'events' | 'minions' | 'conformity';

export interface SavedFilterInput extends Sharing {
  page: FilterPage;
  name: string;
  /** The filters the way the address of the page has them. */
  query: string;
}

export interface SavedFilter extends SavedFilterInput {
  id: number;
  owner: string;
  editable: boolean;
  /** Whether the user may delete and share it. */
  manageable: boolean;
}

const URL = '/api/v1/saved_filters';

export const useSavedFilters = (page: FilterPage) =>
  useQuery({
    queryKey: queryKeys.savedFilters.ofPage(page),
    queryFn: async ({ signal }) =>
      (await apiClient.get<SavedFilter[]>(URL, { params: { page }, signal })).data,
  });

function useFilterChange<T>(change: (input: T) => Promise<unknown>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: change,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.savedFilters.all() }),
  });
}

/** Saves filters, or replaces those with the given ID. */
export const useSaveFilter = () =>
  useFilterChange(({ id, input }: { id?: number; input: SavedFilterInput }) =>
    id === undefined ? apiClient.post(URL, input) : apiClient.put(`${URL}/${id}`, input)
  );

export const useDeleteFilter = () =>
  useFilterChange((id: number) => apiClient.delete(`${URL}/${id}`));
