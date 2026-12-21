import { useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** IDs of what to export. */
export interface ExportChoice {
  jobs: number[];
  playbooks: number[];
  inventories: number[];
}

export interface ImportInput {
  /** The text of the file. */
  content: string;
  /** Whether to change what the user already has under the same names. */
  update: boolean;
  /** Whether to only tell what would happen. */
  check: boolean;
}

export interface ImportResult {
  items: {
    kind: 'inventory' | 'playbook' | 'saved_job';
    name: string;
    action: 'create' | 'update' | 'same' | 'keep';
  }[];
  /** What is wrong. Then nothing was stored. */
  problems: string[];
  stored: boolean;
}

/** Returns the text of a file with the chosen things and all that they need. */
export const useExport = () =>
  useMutation({
    mutationFn: async (choice: ExportChoice) => {
      const params = Object.fromEntries(
        Object.entries(choice)
          .filter(([, ids]: [string, number[]]) => ids.length > 0)
          .map(([kind, ids]: [string, number[]]) => [kind, ids.join(',')])
      );
      return (await apiClient.get<string>('/api/v1/export', { params, responseType: 'text' })).data;
    },
  });

export function useImport() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: ImportInput) =>
      (await apiClient.post<ImportResult>('/api/v1/import', input)).data,
    onSuccess: async ({ stored }) => {
      if (!stored) return;
      await Promise.all(
        [queryKeys.savedJobs.all(), queryKeys.playbooks.all(), queryKeys.inventories.all()].map(
          (queryKey) => queryClient.invalidateQueries({ queryKey })
        )
      );
    },
  });
}
