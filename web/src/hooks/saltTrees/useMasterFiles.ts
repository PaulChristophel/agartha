import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { TreeKind } from './useSaltTrees.ts';

/** A folder in the file_roots or pillar_roots. */
export interface MasterRoot {
  saltenv: string;
  /** Where the folder is on the Salt master. */
  path: string;
  files: string[];
}

/** A file as one of the folders has it. */
export interface MasterCopy {
  path: string;
  content: string;
}

const URL = '/api/v1/netapi/roots';

// Salt puts every answer on its event bus, so don't ask more often than needed.
const OPTIONS = {
  staleTime: 5 * 60 * 1000,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
  retry: false,
};

export const useMasterRoots = (kind: TreeKind) =>
  useQuery({
    ...OPTIONS,
    queryKey: queryKeys.masterFiles.list(kind),
    queryFn: async ({ signal }) =>
      (await apiClient.get<MasterRoot[]>(`${URL}/${kind}`, { signal })).data,
  });

/** Reads every copy of a file, in the order in which Salt looks for it. */
export const useMasterFile = (kind: TreeKind, saltenv: string, path: string) =>
  useQuery({
    ...OPTIONS,
    queryKey: queryKeys.masterFiles.file(kind, saltenv, path),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<MasterCopy[]>(`${URL}/${kind}/file`, {
          params: { saltenv, path },
          signal,
        })
      ).data,
  });
