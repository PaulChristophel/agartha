import { useQuery } from '@tanstack/react-query';

import { apiClient } from './client.ts';
import { useSession } from './session.ts';
import { queryKeys } from './queryKeys.ts';

export interface SaltAccess {
  all_minions: boolean;
  all_jobs: boolean;
  /** The minions that the user can read if not all, as matchers like "web*". */
  targets: string[];
  /** Whether the user may run any command on the Salt master and on all minions. */
  master_commands: boolean;
  /** Whether the user can read the pillar of all minions that they can read. */
  all_pillar: boolean;
  /** The minions whose pillar the user can read if not all, as matchers like "web*". */
  pillar_targets: string[];
  /** Whether the user may delete the cached data of minions. */
  cache_flush: boolean;
}

/** Returns what Salt lets the user read, or undefined until that is known. */
export function useSaltAccess(): SaltAccess | undefined {
  const { status } = useSession();
  const { data } = useQuery({
    queryKey: queryKeys.saltAccess.all(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<SaltAccess>('/api/v1/salt_access', { signal })).data,
    enabled: status === 'authenticated',
    retry: false,
  });
  return data;
}

/** Events and the like belong to no minion and can hold pillar, so they need access to all. */
export const isFullAccess = (access?: SaltAccess) =>
  Boolean(access?.all_minions && access.all_jobs && access.all_pillar);

/** Says why the user can't see events, or nothing if they can or that isn't known yet. */
export function eventsRefusal(access?: SaltAccess): string | undefined {
  if (!access || isFullAccess(access)) return undefined;
  return access.all_minions && access.all_jobs
    ? 'Events can contain pillar, so they are only for users who can read the pillar of all minions.'
    : 'Events are only for users who can manage all minions.';
}
