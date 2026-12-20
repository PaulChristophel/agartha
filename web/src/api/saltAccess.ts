import { useQuery } from '@tanstack/react-query';

import { apiClient } from './client.ts';
import { useSession } from './session.ts';
import { queryKeys } from './queryKeys.ts';

export interface SaltAccess {
  all_minions: boolean;
  all_jobs: boolean;
  /** The minions that the user can read if not all, as matchers like "web*". */
  targets: string[];
  /** Whether the user may run commands on the Salt master with the runner salt.cmd. */
  master_commands: boolean;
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

/** Events and the like belong to no minion, so they need access to all. */
export const isFullAccess = (access?: SaltAccess) =>
  Boolean(access?.all_minions && access.all_jobs);
