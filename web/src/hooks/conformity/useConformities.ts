import { useQuery, keepPreviousData } from '@tanstack/react-query';

import { queryKeys } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

export type ConformityStatus = 'conforming' | 'non_conforming' | 'failed_to_run' | 'no_highstate';

export interface Conformity {
  /** Null if there is no highstate. */
  alter_time: string | null;
  true_count: number;
  false_count: number;
  changed_count: number;
  unchanged_count: number;
  success: boolean;
  status: ConformityStatus;
  id: string;
}

export interface ConformityFilter {
  /** Supports the wildcards * and ?. */
  id?: string;
  status?: ConformityStatus;
  changed?: true;
  stale?: true;
  since?: string;
  until?: string;
  order_by?: string;
}

interface ConformityQuery extends ConformityFilter {
  page: number;
  limit: number;
}

interface ConformityPage {
  results: Conformity[];
  paging: { num_pages: number; count: number };
}

/** The most rows that the API returns at once. */
const MAX_LIMIT = 1000;

async function fetchPage(params: ConformityQuery, signal?: AbortSignal): Promise<ConformityPage> {
  try {
    return (await apiClient.get<ConformityPage>('/api/v1/conformity', { params, signal })).data;
  } catch (error) {
    // The API answers 404 when nothing matches.
    if (isApiError(error) && error.status === 404) {
      return { results: [], paging: { num_pages: 0, count: 0 } };
    }
    throw error;
  }
}

export const useConformities = (params: ConformityQuery) =>
  useQuery({
    queryKey: queryKeys.conformity.list(params),
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) => fetchPage(params, signal),
  });

export async function fetchAllConformities(filter: ConformityFilter): Promise<Conformity[]> {
  const first = await fetchPage({ ...filter, page: 1, limit: MAX_LIMIT });
  const rest = await Promise.all(
    Array.from({ length: Math.max(0, first.paging.num_pages - 1) }, (_, index) =>
      fetchPage({ ...filter, page: index + 2, limit: MAX_LIMIT })
    )
  );
  return [first, ...rest].flatMap((page) => page.results);
}
