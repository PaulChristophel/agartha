import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';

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
}

/** A setting as Agartha read it at startup. */
export interface Setting {
  key: string;
  env: string;
  /** Empty for secrets. */
  value: string;
  source: 'environment' | 'file' | 'default';
  secret: boolean;
  /** Whether a secret has a value. */
  set: boolean;
}

export interface AdminStatus {
  migration: number;
  dirty: boolean;
  /** Empty if salt-api answered. */
  salt: string;
  salt_url: string;
  users: number;
  active: number;
  superusers: number;
}

const URL = '/api/v1/admin';

export const useAdminUsers = () =>
  useQuery({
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

export const useAdminStatus = () =>
  useQuery({
    queryKey: ['admin', 'status'],
    queryFn: async ({ signal }) =>
      (await apiClient.get<AdminStatus>(`${URL}/status`, { signal })).data,
  });

/** Makes a user a superuser or not, or lets them sign in or not. */
export const useChangeUser = () => {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...change }: { id: number; is_superuser?: boolean; is_active?: boolean }) =>
      apiClient.put<AdminUser>(`${URL}/users/${id}`, change),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin'] }),
  });
};
