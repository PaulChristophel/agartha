import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface PlaybookInput {
  name: string;
  description: string;
  shared: boolean;
  content: string;
}

export interface Playbook {
  id: number;
  name: string;
  description: string;
  shared: boolean;
  owner: string;
  editable: boolean;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface PlaybookDetail extends Playbook {
  content_version: number;
  content: string;
  checksum: string;
  warnings: string[];
}

export interface PlaybookVersion {
  version: number;
  author: string;
  created_at: string;
}

const URL = '/api/v1/playbooks';

export const usePlaybooks = () =>
  useQuery({
    queryKey: queryKeys.playbooks.list(),
    queryFn: async ({ signal }) => (await apiClient.get<Playbook[]>(URL, { signal })).data,
  });

/** Loads the given version, or the latest one. */
export const usePlaybook = (id: string, version: string | null) =>
  useQuery({
    queryKey: queryKeys.playbooks.detail(id, version),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<PlaybookDetail>(`${URL}/${encodeURIComponent(id)}`, {
          params: version ? { version } : undefined,
          signal,
        })
      ).data,
    // A newer version must not replace what is being edited.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    // Always start editing from what is stored now.
    gcTime: 0,
  });

export const usePlaybookVersions = (id: number) =>
  useQuery({
    queryKey: queryKeys.playbooks.versions(id),
    queryFn: async ({ signal }) =>
      (await apiClient.get<PlaybookVersion[]>(`${URL}/${id}/versions`, { signal })).data,
  });

/** Stores a new playbook, or changes the given one. */
export function useSavePlaybook() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ playbook, input }: { playbook?: Playbook; input: PlaybookInput }) =>
      (playbook
        ? await apiClient.put<PlaybookDetail>(`${URL}/${playbook.id}`, {
            ...input,
            version: playbook.version,
          })
        : await apiClient.post<PlaybookDetail>(URL, input)
      ).data,
    onSuccess: async (saved) => {
      queryClient.setQueryData(queryKeys.playbooks.detail(String(saved.id), null), saved);
      await queryClient.invalidateQueries({ queryKey: queryKeys.playbooks.all() });
    },
  });
}

export function useDeletePlaybook() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.playbooks.list() }),
  });
}

export const useImportPlaybook = () =>
  useMutation({
    mutationFn: async (url: string) =>
      (await apiClient.post<{ name: string; content: string }>(`${URL}/import`, { url })).data,
  });
