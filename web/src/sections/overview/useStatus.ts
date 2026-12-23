import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** Asks once a minute whether the Salt API answers. */
const useStatus = () => {
  const { data, isPending, isError } = useQuery({
    queryKey: queryKeys.versions.status(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<{ return?: unknown }>('/api/v1/netapi', { signal })).data?.return ===
      'Welcome',
    refetchInterval: 60_000,
  });
  return { status: data && !isError ? 'OK' : 'Error', isStatusLoading: isPending };
};

export default useStatus;
