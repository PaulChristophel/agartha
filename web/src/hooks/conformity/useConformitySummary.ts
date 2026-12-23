import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { ConformityStatus } from './useConformities.ts';

export interface ConformitySummary extends Record<ConformityStatus, number> {
  total: number;
  changed: number;
  /** Minions whose last check-in was more than stale_days before the refresh. */
  stale: number;
  stale_days: number;
  /** When the data was collected, or null without minions. */
  refreshed_at: string | null;
}

export const useConformitySummary = () =>
  useQuery({
    queryKey: queryKeys.conformity.summary(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<ConformitySummary>('/api/v1/conformity/summary', { signal })).data,
  });

const DAY_MS = 24 * 60 * 60_000;

/** Whether a check-in is as old as those that the summary counts as stale. */
export const isStale = (checkIn: string | null, summary?: ConformitySummary) =>
  Boolean(checkIn && summary?.refreshed_at) &&
  Date.parse(checkIn!) < Date.parse(summary!.refreshed_at!) - summary!.stale_days * DAY_MS;
