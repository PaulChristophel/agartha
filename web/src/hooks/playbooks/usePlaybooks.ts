import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

export interface PlaybookInput extends Sharing {
  name: string;
  description: string;
  /** A single-file playbook, or the one that a project starts with. */
  content: string;
  /** A zip file in base64 with the whole project, or empty. */
  archive: string;
  /** The path of the playbook in the project. */
  entry: string;
  /** New contents of files in the project by path, or null for deleted files. */
  changes: Record<string, string | null>;
}

/** Chooses a Git repository. */
export interface SourceInput {
  url: string;
  /** A branch or tag, or empty for the default branch. */
  ref: string;
  folder: string;
  /** The path of the playbook in the folder. */
  entry: string;
  /** What an SSH server must identify itself with, as looking the repository up returned it. */
  host_key: string;
  /** The Git access token to use or, for SSH, the SSH key. */
  credential_id: number | null;
  /** Whether the server looks for new commits on its own. */
  automatic: boolean;
}

/** The Git repository that a playbook follows. */
export interface PlaybookSource extends SourceInput {
  commit: string;
  /** Why the last look failed, or empty. */
  error: string;
  checked_at: string;
  /** Who chose it. */
  user: string;
}

export interface Playbook extends Sharing {
  id: number;
  name: string;
  description: string;
  owner: string;
  editable: boolean;
  /** Whether the user may delete and share it. */
  manageable: boolean;
  version: number;
  /** While it follows a repository, its contents can’t be edited. */
  source?: PlaybookSource | null;
  created_at: string;
  updated_at: string;
}

export interface PlaybookDetail extends Playbook {
  content_version: number;
  content: string;
  archive: string | null;
  entry: string;
  entries: string[];
  files: string[];
  checksum: string;
  groups: string[];
  /** The files whose contents must be installed before the playbook runs. */
  requirements: { file: string; type: 'role' | 'collection' }[];
  warnings: string[];
}

/** A playbook or project that was read but isn't stored yet. */
export interface ImportedPlaybook {
  name: string;
  content: string;
  archive: string | null;
  entry: string;
  entries: string[] | null;
  files: string[] | null;
  warnings: string[] | null;
}

/** What a Git repository holds. */
export interface Repository extends ImportedPlaybook {
  url: string;
  ref: string;
  folder: string;
  commit: string;
  /** Minutes between two looks for new commits, or 0 if the server doesn’t do that. */
  every: number;
  /** What the server identified itself with, for SSH. */
  host_key: string;
  fingerprint: string;
}

export interface PlaybookVersion {
  version: number;
  /** Where it comes from, if the playbook followed a repository. */
  commit?: string;
  author: string;
  created_at: string;
}

const URL = '/api/v1/playbooks';

export const usePlaybooks = (enabled = true) =>
  useQuery({
    enabled,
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
    mutationFn: async (source: { url: string } | { archive: string }) =>
      (await apiClient.post<ImportedPlaybook>(`${URL}/import`, source)).data,
  });

/** Reads a repository without storing anything. */
export const useLookUpRepository = () =>
  useMutation({
    mutationFn: async (source: Omit<SourceInput, 'entry' | 'automatic' | 'host_key'>) =>
      (await apiClient.post<Repository>(`${URL}/git`, source)).data,
  });

/** Changes what a playbook follows: `sync` looks for new commits, and null stops following. */
export function usePlaybookSource() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, source }: { id: number; source: SourceInput | 'sync' | null }) => {
      const url = `${URL}/${id}`;
      if (source === 'sync') return (await apiClient.post<PlaybookDetail>(`${url}/sync`)).data;
      if (!source) return (await apiClient.delete<PlaybookDetail>(`${url}/source`)).data;
      return (await apiClient.put<PlaybookDetail>(`${url}/source`, source)).data;
    },
    onSuccess: (saved) => {
      queryClient.setQueryData(queryKeys.playbooks.detail(String(saved.id), null), saved);
    },
    // A failure is stored too.
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.playbooks.list() }),
  });
}
