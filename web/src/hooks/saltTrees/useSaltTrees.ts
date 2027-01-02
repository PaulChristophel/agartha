import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

export type TreeKind = 'states' | 'pillar';

interface TreeSettings extends Sharing {
  description: string;
  /** Whether the Salt master gets the latest version. */
  served: boolean;
  /** Compound targets of the minions that get the pillar, or the states with each highstate. */
  minions: string[];
}

/** An inventory whose minions get states or pillar, with the target that Salt uses. */
export interface TreeInventory {
  id: number;
  name: string;
  tgt: string;
  tgtType: string;
  /** Whether that still is the target of the inventory. */
  state: 'current' | 'changed' | 'deleted';
}

export interface TreeInput extends TreeSettings {
  kind: TreeKind;
  name: string;
  /** The environment of Salt that has the states or the pillar. */
  saltenv: string;
  /** The IDs of inventories whose minions get it too. */
  inventories: number[];
  /** New text by path, or null for deleted files. */
  changes: Record<string, string | null>;
  /** New files that aren’t text by path, in base64. */
  uploads: Record<string, string>;
}

/** States or pillar that users write in Agartha. */
export interface SaltTree extends TreeSettings {
  id: number;
  kind: TreeKind;
  name: string;
  saltenv: string;
  inventories: TreeInventory[];
  owner: string;
  editable: boolean;
  /** Whether the user may delete and share it. */
  manageable: boolean;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface SaltTreeDetail extends SaltTree {
  content_version: number;
  /** A zip file in base64 with all files. */
  archive: string;
  files: string[];
}

export interface SaltTreeVersion {
  version: number;
  author: string;
  created_at: string;
}

const URL = '/api/v1/salt_trees';

export const useSaltTrees = (kind: TreeKind) =>
  useQuery({
    queryKey: queryKeys.saltTrees.list(kind),
    queryFn: async ({ signal }) =>
      (await apiClient.get<SaltTree[]>(URL, { params: { kind }, signal })).data,
  });

/** Loads the given version, or the latest one. */
export const useSaltTree = (id: string, version: string | null) =>
  useQuery({
    queryKey: queryKeys.saltTrees.detail(id, version),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<SaltTreeDetail>(`${URL}/${encodeURIComponent(id)}`, {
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

export const useSaltTreeVersions = (id: number) =>
  useQuery({
    queryKey: queryKeys.saltTrees.versions(id),
    queryFn: async ({ signal }) =>
      (await apiClient.get<SaltTreeVersion[]>(`${URL}/${id}/versions`, { signal })).data,
  });

/** Stores something new, or changes the given one, starting from the version that it shows. */
export function useSaveSaltTree() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ tree, input }: { tree?: SaltTreeDetail; input: TreeInput }) =>
      (tree
        ? await apiClient.put<SaltTreeDetail>(`${URL}/${tree.id}`, {
            ...input,
            from: tree.content_version,
            version: tree.version,
          })
        : await apiClient.post<SaltTreeDetail>(URL, input)
      ).data,
    onSuccess: async (saved) => {
      queryClient.setQueryData(queryKeys.saltTrees.detail(String(saved.id), null), saved);
      await queryClient.invalidateQueries({ queryKey: queryKeys.saltTrees.all() });
    },
  });
}

export function useDeleteSaltTree() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id }: SaltTree) => apiClient.delete(`${URL}/${id}`),
    onSuccess: (_, { kind }) =>
      queryClient.invalidateQueries({ queryKey: queryKeys.saltTrees.list(kind) }),
  });
}
