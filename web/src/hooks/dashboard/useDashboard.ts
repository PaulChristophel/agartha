import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface TroubledDevice {
  host: string;
  unreachable: boolean;
  failures: number;
  run_id: number;
  run_name: string;
  updated_at: string;
}

export interface TroubledList {
  id: number;
  name: string;
  count: number;
  devices: TroubledDevice[];
}

export interface SyncProblem {
  kind: 'playbook' | 'inventory';
  id: number;
  name: string;
  error: string;
  checked_at: string;
}

const get = async <T>(url: string, signal: AbortSignal) =>
  (await apiClient.get<T>(url, { signal })).data;

/** Devices where the last playbook failed or that it couldn't reach, by device list. */
export const useTroubledDevices = () =>
  useQuery({
    queryKey: queryKeys.dashboard.devices(),
    queryFn: ({ signal }) => get<TroubledList[]>('/api/v1/dashboard/devices', signal),
    refetchInterval: 60_000,
  });

/** Playbooks and device lists whose last look at their source failed. */
export const useSyncProblems = () =>
  useQuery({
    queryKey: queryKeys.dashboard.syncProblems(),
    queryFn: ({ signal }) => get<SyncProblem[]>('/api/v1/dashboard/sync_problems', signal),
    refetchInterval: 5 * 60_000,
  });
