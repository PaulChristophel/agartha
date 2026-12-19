import { isApiError } from 'src/api/client.ts';

/** Prefers the explanation from the API over the generic request error. */
export function errorMessage(error: unknown): string {
  if (isApiError(error)) {
    const details = error.details as { message?: unknown } | null;
    if (typeof details?.message === 'string') return details.message;
  }
  return error instanceof Error ? error.message : 'Something went wrong.';
}
