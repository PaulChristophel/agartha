import { AuthUser } from 'src/hooks/auth/authUser.ts';

import { apiClient } from './client.ts';

export interface LoginRequest {
  username: string;
  password: string;
  method: string;
  /** From the authenticator app, or a recovery code. */
  code?: string;
}

export interface AuthMethodsResponse {
  auth_methods: string[];
  /** What to call the OpenID Connect provider. */
  oidc_name?: string;
}

export async function getAuthMethods(signal?: AbortSignal): Promise<AuthMethodsResponse> {
  const { data } = await apiClient.get<AuthMethodsResponse>('/auth/method', { signal });
  return data;
}

export async function login(credentials: LoginRequest): Promise<void> {
  await apiClient.post('/auth/token', credentials);
}

export async function getSession(signal?: AbortSignal): Promise<AuthUser> {
  const { data } = await apiClient.get<AuthUser>('/auth/session', { signal });
  return data;
}

/** Returns where the browser must go to also sign out of CAS or the OpenID Connect provider. */
export async function logout(): Promise<string | undefined> {
  const { data } = await apiClient.post<{ logout_url?: string } | ''>('/auth/logout');
  return data ? data.logout_url : undefined;
}
