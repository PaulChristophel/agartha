import axios, { AxiosError, AxiosResponse } from 'axios';

import { sessionStore } from './session.ts';

export class ApiError<T = unknown> extends Error {
  readonly status: number | null;
  readonly code: string | null;
  readonly details: T | null;
  readonly cancelled: boolean;
  readonly response: AxiosResponse<T> | undefined;

  constructor(error: AxiosError<T>) {
    super(error.message || 'Request failed', { cause: error });
    this.name = 'ApiError';
    this.status = error.response?.status ?? null;
    this.code = error.code ?? null;
    this.details = error.response?.data ?? null;
    this.cancelled = axios.isCancel(error) || error.code === AxiosError.ERR_CANCELED;
    this.response = error.response;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}

export const apiClient = Object.assign(
  axios.create({
    withCredentials: true,
  }),
  { isAxiosError: isApiError }
);

declare module 'axios' {
  interface AxiosRequestConfig {
    /** Set once a Salt request was sent again with a new Salt token. */
    saltRetried?: boolean;
  }
}

/** These answer 401 to a wrong password, which says nothing about the session. */
const PASSWORD_URLS = ['/auth/token', '/auth/two_factor/setup', '/auth/two_factor/enable'];
const SALT_URL = '/api/v1/netapi';
const SALT_LOGIN_URL = `${SALT_URL}/login`;
let renewal: Promise<unknown> | null = null;

/** Gets a new Salt token. Requests that fail together share one. */
function renewSaltToken(): Promise<unknown> {
  renewal ??= apiClient.post(SALT_LOGIN_URL, {}).finally(() => {
    renewal = null;
  });
  return renewal;
}

apiClient.interceptors.response.use(
  (response) => response,
  async (error: unknown) => {
    if (!axios.isAxiosError(error)) throw error;

    const { config } = error;
    const url = config?.url ?? '';
    if (error.response?.status === 401 && !PASSWORD_URLS.includes(url)) {
      if (config && url.startsWith(SALT_URL) && url !== SALT_LOGIN_URL) {
        // Salt answers 401 both when its token is gone and when the user may not run the command.
        // Nothing ran in either case, so it is safe to send the request again with a new token.
        if (!config.saltRetried) {
          try {
            await renewSaltToken();
          } catch {
            // If the session is over, the failed renewal has ended it.
            throw new ApiError(error);
          }
          return apiClient.request({ ...config, saltRetried: true });
        }
      } else {
        sessionStore.clear();
      }
    }
    throw new ApiError(error);
  }
);
