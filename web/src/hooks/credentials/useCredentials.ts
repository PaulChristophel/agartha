import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

export type CredentialKind =
  'secret_variables' | 'vault_password' | 'ssh_key' | 'device_login' | 'git_token';

export const KINDS: [CredentialKind, string][] = [
  ['secret_variables', 'Secret variables'],
  ['vault_password', 'Ansible Vault password'],
  ['ssh_key', 'SSH private key'],
  ['device_login', 'Device login'],
  ['git_token', 'Git access token'],
];

export const kindLabel = (kind: string) => KINDS.find(([value]) => value === kind)?.[1] ?? kind;

/** A stored credential. Its secret never leaves the server. */
export interface Credential extends Sharing {
  id: number;
  name: string;
  kind: CredentialKind;
  description: string;
  username: string;
  /** The variables that it sets. */
  variables: string[];
  owner: string;
  editable: boolean;
  created_at: string;
  updated_at: string;
}

export interface CredentialSecret {
  password?: string;
  variables?: Record<string, unknown>;
  private_key?: string;
  token?: string;
  /** What sudo asks for, if it isn’t the password. */
  become_password?: string;
}

export interface CredentialInput extends Sharing {
  name: string;
  kind: CredentialKind;
  description: string;
  username: string;
  variable: string;
  /** Left out to keep the stored secret. */
  secret?: CredentialSecret;
}

const URL = '/api/v1/credentials';

export const useCredentialStatus = () =>
  useQuery({
    queryKey: queryKeys.credentials.status(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<{ enabled: boolean }>(`${URL}/status`, { signal })).data.enabled,
    staleTime: Infinity,
  });

export const useCredentials = (everyone = false, enabled = true) =>
  useQuery({
    enabled,
    queryKey: queryKeys.credentials.list(everyone),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Credential[]>(URL, { params: everyone ? { all: true } : {}, signal }))
        .data,
  });

export function useSaveCredential() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, input }: { id?: number; input: CredentialInput }) =>
      (id === undefined
        ? await apiClient.post<Credential>(URL, input)
        : await apiClient.put<Credential>(`${URL}/${id}`, input)
      ).data,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.credentials.all() }),
  });
}

export function useDeleteCredential() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.credentials.all() }),
  });
}
