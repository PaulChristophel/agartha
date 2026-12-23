import { useRef, useEffect } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

interface RefreshStatus {
  status: string;
  message: string;
}

const URL = '/api/v1/conformity/refresh';
const POLL_MS = 1000;

/** Refreshes the conformity data on the server, and reloads the lists once that is done. */
export default function useConformityRefresh() {
  const queryClient = useQueryClient();
  const status = useQuery({
    queryKey: queryKeys.conformity.refresh(),
    queryFn: async ({ signal }) => (await apiClient.get<RefreshStatus>(URL, { signal })).data,
    staleTime: 0,
    refetchInterval: (query) => (query.state.data?.status === 'pending' ? POLL_MS : false),
  });
  const start = useMutation({
    mutationFn: async () => {
      const { data } = await apiClient.post<RefreshStatus>(URL, {});
      // A status request from before the refresh must not end the wait for it.
      await queryClient.cancelQueries({ queryKey: queryKeys.conformity.refresh() });
      queryClient.setQueryData(queryKeys.conformity.refresh(), { ...data, status: 'pending' });
    },
  });

  const pending = status.data?.status === 'pending';
  const wasPending = useRef(false);
  useEffect(() => {
    if (wasPending.current && !pending) {
      void queryClient.invalidateQueries({ queryKey: queryKeys.conformity.lists() });
    }
    wasPending.current = pending;
  }, [pending, queryClient]);

  return {
    refresh: () => start.mutate(),
    isRefreshing: start.isPending || pending,
    error: start.error ?? status.error,
  };
}
