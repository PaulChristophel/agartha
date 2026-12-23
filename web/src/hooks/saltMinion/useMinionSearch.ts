import { useQuery } from '@tanstack/react-query';

import { queryKeys } from 'src/api/queryKeys.ts';

import { fetchPage } from '../usePage.ts';
import type { Minion } from './useMinionPaginated.ts';

const NOTHING: string[] = [];

/** Finds the first minions with a text anywhere in their ID. */
export default function useMinionSearch(text: string) {
  const params = { minion_id: `*${text}*`, order_by: 'minion_id asc', page: 1, per_page: 8 };
  const { data, isLoading, error } = useQuery({
    queryKey: queryKeys.saltMinions.list(params),
    queryFn: ({ signal }) => fetchPage<Minion>('/api/v1/salt_minion', params, signal),
    // One letter is in nearly every name.
    enabled: text.length > 1,
  });
  return {
    minions: data?.results.map((minion) => minion.minion_id) ?? NOTHING,
    count: data?.paging.count ?? 0,
    isLoading,
    error,
  };
}
