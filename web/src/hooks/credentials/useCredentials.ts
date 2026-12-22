import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

export type CredentialKind =
  | 'secret_variables'
  | 'vault_password'
  | 'ssh_key'
  | 'device_login'
  | 'git_token'
  | 'hashicorp_vault'
  | 'onepassword'
  | 'aws_secrets_manager'
  | 'azure_key_vault'
  | 'custom';

export const KINDS: [CredentialKind, string][] = [
  ['secret_variables', 'Secret variables'],
  ['vault_password', 'Ansible Vault password'],
  ['ssh_key', 'SSH private key'],
  ['device_login', 'Device login'],
  ['git_token', 'Git access token'],
  ['hashicorp_vault', 'Sign-in to HashiCorp Vault'],
  ['onepassword', 'Sign-in to 1Password'],
  ['aws_secrets_manager', 'Sign-in to AWS Secrets Manager'],
  ['azure_key_vault', 'Sign-in to Azure Key Vault'],
];

/** One value that a credential of a custom type holds. */
export interface CredentialField {
  /** Stands for the value in templates, such as {{ token }}. */
  id: string;
  label: string;
  help: string;
  secret: boolean;
  multiline: boolean;
  optional: boolean;
}

/** Where the values of a custom type go. Each value is a template. */
export interface CredentialInjectors {
  variables: Record<string, string>;
  environment: Record<string, string>;
  /** By the variable that gets the path of the file. */
  files: Record<string, string>;
}

/** A kind of credential that a superuser defined. */
export interface CredentialType {
  id: number;
  name: string;
  description: string;
  fields: CredentialField[];
  injectors: CredentialInjectors;
  /** How many credentials have it. */
  credentials: number;
}

export type CredentialTypeInput = Pick<
  CredentialType,
  'name' | 'description' | 'fields' | 'injectors'
>;

/** Whether it signs in to a store that holds the secrets of other credentials. Runs can’t use it. */
export const isSecretStore = ({ kind }: { kind: CredentialKind }) =>
  kind === 'hashicorp_vault' ||
  kind === 'onepassword' ||
  kind === 'aws_secrets_manager' ||
  kind === 'azure_key_vault';

/** How to reach a secret store. */
export interface StoreSettings {
  address: string;
  namespace: string;
  auth: 'token' | 'approle' | '';
  role_id: string;
  mount: string;
  /** For AWS. */
  region?: string;
  access_key_id?: string;
  /** For Azure: the service principal. */
  tenant_id?: string;
  client_id?: string;
}

export const kindLabel = (kind: string) => KINDS.find(([value]) => value === kind)?.[1] ?? kind;

/** The kind of a credential, or the name of its custom type. */
export const credentialKind = ({ kind, type_name }: Pick<Credential, 'kind' | 'type_name'>) =>
  kind === 'custom' ? (type_name ?? 'Custom') : kindLabel(kind);

/** A stored credential. Its secret never leaves the server. */
export interface Credential extends Sharing {
  id: number;
  name: string;
  kind: CredentialKind;
  description: string;
  username: string;
  /** The type of a custom credential. */
  type_id?: number | null;
  type_name?: string;
  /** The values of a custom credential that aren’t secret. */
  inputs?: Record<string, string>;
  /** The variables that it sets. */
  variables: string[];
  owner: string;
  settings?: StoreSettings;
  /** The credential of the secret store that holds the secret, if Agartha doesn’t. */
  store_id?: number | null;
  /** Where each part of the secret is in the store. */
  references?: Record<string, string>;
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
  /** The secret values of a custom credential. Those left out keep their stored values. */
  fields?: Record<string, string>;
}

export interface CredentialInput extends Sharing {
  name: string;
  kind: CredentialKind;
  description: string;
  username: string;
  variable: string;
  type_id?: number;
  inputs?: Record<string, string>;
  /** Left out to keep the stored secret. */
  secret?: CredentialSecret;
  settings?: StoreSettings;
  store_id?: number | null;
  references?: Record<string, string>;
}

const URL = '/api/v1/credentials';

interface CredentialStatus {
  enabled: boolean;
  /** The hosts whose secret stores can be used. */
  store_hosts?: string[];
}

function useStatus<T>(select: (status: CredentialStatus) => T) {
  return useQuery({
    queryKey: queryKeys.credentials.status(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<CredentialStatus>(`${URL}/status`, { signal })).data,
    staleTime: Infinity,
    select,
  });
}

export const useCredentialStatus = () => useStatus(({ enabled }) => enabled);

const storeHosts = ({ store_hosts = [] }: CredentialStatus) => store_hosts;

export const useStoreHosts = () => useStatus(storeHosts);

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

const TYPES = '/api/v1/credential-types';

export const useCredentialTypes = () =>
  useQuery({
    queryKey: queryKeys.credentials.types(),
    queryFn: async ({ signal }) => (await apiClient.get<CredentialType[]>(TYPES, { signal })).data,
  });

export function useSaveCredentialType() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, input }: { id?: number; input: CredentialTypeInput }) =>
      (id === undefined
        ? await apiClient.post<CredentialType>(TYPES, input)
        : await apiClient.put<CredentialType>(`${TYPES}/${id}`, input)
      ).data,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.credentials.all() }),
  });
}

export function useDeleteCredentialType() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${TYPES}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.credentials.all() }),
  });
}
