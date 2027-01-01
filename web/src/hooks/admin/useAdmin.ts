import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** An account as superusers see it. */
export interface AdminUser {
  id: number;
  username: string;
  name: string;
  email: string;
  is_superuser: boolean;
  is_active: boolean;
  last_login: string | null;
  date_joined: string;
  /** Teams that the user was added to by hand. */
  teams: number;
  /** Whether the user has a second factor. */
  two_factor: boolean;
  /** A service account, which never needs a second factor. */
  two_factor_exempt: boolean;
  /** A service account that can’t sign in and only uses its API tokens. */
  tokens_only: boolean;
}

/** A notification channel as superusers see it: the address of a webhook stays secret. */
export interface ShownChannel {
  name: string;
  type: 'email' | 'teams' | 'slack' | 'webhook';
  to: string[];
  has_url: boolean;
}

/** A notification channel to store. A channel without a url keeps the address it had. */
export interface ChannelInput {
  name: string;
  type: ShownChannel['type'];
  url: string;
  to: string[];
}

/** A setting that Agartha runs with. */
export interface Setting {
  key: string;
  env: string;
  /** Empty for secrets. */
  value: string;
  source: 'environment' | 'file' | 'database' | 'default';
  secret: boolean;
  /** Whether a secret has a value. */
  set: boolean;
  /** Whether superusers can change it on this page. */
  editable: boolean;
  /** Where the operators fixed an editable setting, so that it can't be changed here. */
  locked?: 'environment' | 'file';
  /** Whether this page stored a value, which may be unused. */
  stored: boolean;
  /** Why a stored value isn't used, if it isn't. */
  ignored?: string;
  /** The notification channels, for notifications.channels. */
  channels?: ShownChannel[];
}

export interface AdminStatus {
  migration: number;
  dirty: boolean;
  /** Whether “agartha migrate” has to run for this version of Agartha. */
  outdated: boolean;
  /** The tables and columns that the database lacks. */
  missing: string[];
  /** Empty if salt-api answered. */
  salt: string;
  salt_url: string;
  users: number;
  active: number;
  superusers: number;
}

const URL = '/api/v1/admin';

export const useAdminUsers = (enabled = true) =>
  useQuery({
    enabled,
    queryKey: ['admin', 'users'],
    queryFn: async ({ signal }) =>
      (await apiClient.get<AdminUser[]>(`${URL}/users`, { signal })).data,
  });

export const useSettings = () =>
  useQuery({
    queryKey: ['admin', 'settings'],
    queryFn: async ({ signal }) =>
      (await apiClient.get<Setting[]>(`${URL}/settings`, { signal })).data,
  });

/** A table of Salt that grows all the time. */
export interface StoredTable {
  name: string;
  bytes: number;
  /** An estimate, or null if the database has none yet. */
  rows: number | null;
  oldest: string | null;
  /** After how many days Agartha deletes rows, or 0 if it doesn’t. */
  keep_days: number;
}

export const useStorage = () =>
  useQuery({
    queryKey: ['admin', 'storage'],
    queryFn: async ({ signal }) =>
      (await apiClient.get<StoredTable[]>(`${URL}/storage`, { signal })).data,
  });

export const useAdminStatus = () =>
  useQuery({
    queryKey: ['admin', 'status'],
    queryFn: async ({ signal }) =>
      (await apiClient.get<AdminStatus>(`${URL}/status`, { signal })).data,
  });

/** The settings, the token limits and the channels follow a changed setting. */
const useSettingSaved = () => {
  const queryClient = useQueryClient();
  return (settings: Setting[]) => {
    queryClient.setQueryData(['admin', 'settings'], settings);
    void queryClient.invalidateQueries({ queryKey: ['admin', 'storage'] });
    void queryClient.invalidateQueries({ queryKey: queryKeys.tokens.limits() });
    void queryClient.invalidateQueries({ queryKey: queryKeys.schedules.channels() });
  };
};

/** Stores a value for an editable setting, which takes effect at once. */
export const useChangeSetting = () => {
  const saved = useSettingSaved();
  return useMutation({
    mutationFn: async ({ key, value }: { key: string; value: unknown }) =>
      (await apiClient.put<Setting[]>(`${URL}/settings/${encodeURIComponent(key)}`, { value }))
        .data,
    onSuccess: saved,
  });
};

/** Removes the stored value of a setting, so that the default applies again. */
export const useResetSetting = () => {
  const saved = useSettingSaved();
  return useMutation({
    mutationFn: async (key: string) =>
      (await apiClient.delete<Setting[]>(`${URL}/settings/${encodeURIComponent(key)}`)).data,
    onSuccess: saved,
  });
};

/** Removes the second factor of a user who lost it, and ends their sessions. */
export const useResetTwoFactor = () => {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/users/${id}/two_factor`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin'] }),
  });
};

/** Makes a user a superuser or not, lets them sign in or not, or marks a service account. */
export const useChangeUser = () => {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      ...change
    }: {
      id: number;
      is_superuser?: boolean;
      is_active?: boolean;
      two_factor_exempt?: boolean;
      tokens_only?: boolean;
    }) => apiClient.put<AdminUser>(`${URL}/users/${id}`, change),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin'] }),
  });
};
