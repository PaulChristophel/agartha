import { useQuery } from '@tanstack/react-query';

import { executeWheel } from 'src/api/salt.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

/** Fingerprints by state and minion. A minion can have several denied keys. */
export type Fingerprints = Partial<Record<string, Record<string, string | string[]>>>;

/** Loads the fingerprints of keys from the database, or from Salt if its keys aren't there. */
const useFingerprints = (minions: string[]) =>
  useQuery({
    queryKey: queryKeys.saltKeys.fingerprints(minions),
    queryFn: async ({ signal }) => {
      try {
        const { data } = await apiClient.post<Fingerprints>(
          '/api/v1/salt_keys/minion_keys/fingerprints',
          { minions },
          { signal }
        );
        return data;
      } catch (error) {
        // The API answers 404 without the table.
        if (!isApiError(error) || error.status !== 404) throw error;
      }
      return executeWheel<{ fun: string; match: string[] }, Fingerprints>(
        { fun: 'key.finger', match: minions },
        signal
      );
    },
    // A minion can get a new key at any time, and an old fingerprint would then mislead.
    staleTime: 0,
    gcTime: 0,
  });

export default useFingerprints;
