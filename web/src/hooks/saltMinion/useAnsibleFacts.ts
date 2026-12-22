import axios from 'axios';
import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** The facts that Ansible last gathered on a minion, when a playbook ran on the minion itself. */
export interface AnsibleFacts {
  minion: string;
  run_id: number;
  run_name: string;
  facts: Record<string, unknown>;
  facts_at: string;
}

/** Reads the Ansible facts of a minion. It gives null when no playbook gathered any there. */
const useAnsibleFacts = (minionID: string) =>
  useQuery({
    queryKey: queryKeys.saltMinions.ansibleFacts(minionID),
    queryFn: async ({ signal }) => {
      try {
        return (
          await apiClient.get<AnsibleFacts>(
            `/api/v1/salt_minion/${encodeURIComponent(minionID)}/ansible_facts`,
            { signal }
          )
        ).data;
      } catch (err) {
        if (axios.isAxiosError(err) && err.response?.status === 404) {
          return null;
        }
        throw err;
      }
    },
    enabled: Boolean(minionID),
  });

export default useAnsibleFacts;
