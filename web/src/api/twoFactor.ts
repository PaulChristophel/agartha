import type { LoginRequest } from './auth.ts';
import { apiClient, isApiError } from './client.ts';

/** What users see of their own second factor. */
export interface TwoFactorStatus {
  /** Whether a second factor can be set up here. */
  available: boolean;
  enabled: boolean;
  required: boolean;
  /** How many recovery codes are left. */
  recovery_codes: number;
  /** The ways to sign in that ask for it. */
  methods: string[];
}

export interface TwoFactorSetup {
  /** For typing into the app. */
  secret: string;
  /** What the QR code holds. */
  address: string;
}

const URL = '/auth/two_factor';

export async function getTwoFactor(signal?: AbortSignal): Promise<TwoFactorStatus> {
  return (await apiClient.get<TwoFactorStatus>(URL, { signal })).data;
}

/** Makes a secret for the authenticator app. It doesn’t count until enableTwoFactor gets a code. */
export async function setupTwoFactor(credentials: LoginRequest): Promise<TwoFactorSetup> {
  return (await apiClient.post<TwoFactorSetup>(`${URL}/setup`, credentials)).data;
}

/** Turns the second factor on, signs in, and returns the recovery codes. */
export async function enableTwoFactor(credentials: LoginRequest): Promise<string[]> {
  return (await apiClient.post<{ recovery_codes: string[] }>(`${URL}/enable`, credentials)).data
    .recovery_codes;
}

/** Turns the second factor off. Returns whether the user is still signed in. */
export async function disableTwoFactor(code: string): Promise<boolean> {
  return (await apiClient.post(`${URL}/disable`, { code })).status !== 204;
}

export async function renewRecoveryCodes(code: string): Promise<string[]> {
  return (await apiClient.post<{ recovery_codes: string[] }>(`${URL}/recovery_codes`, { code }))
    .data.recovery_codes;
}

/** What a sign-in with the right password still lacks, if that is why it failed. */
export function missingFactor(error: unknown): 'code' | 'setup' | undefined {
  if (!isApiError(error)) return undefined;
  const missing = (error.details as { two_factor?: unknown } | null)?.two_factor;
  return missing === 'code' || missing === 'setup' ? missing : undefined;
}
