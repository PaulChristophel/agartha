import { useQuery, keepPreviousData } from '@tanstack/react-query';

import type { QueryKey } from 'src/api/queryKeys.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

interface Page<Row> {
  results: Row[];
  paging: { num_pages: number; count: number };
}

export interface PageOptions {
  /** Shows the old rows until the new ones arrive. Only for lists that stay the same list. */
  keepPrevious?: boolean;
}

export async function fetchPage<Row>(
  url: string,
  params: object,
  signal?: AbortSignal
): Promise<Page<Row>> {
  try {
    return (await apiClient.get<Page<Row>>(url, { params, signal })).data;
  } catch (failure) {
    // The API answers 404 when nothing matches.
    if (isApiError(failure) && failure.status === 404) {
      return { results: [], paging: { num_pages: 0, count: 0 } };
    }
    throw failure;
  }
}

// The same list each time, so that effects that depend on it don’t run again and again.
const NOTHING: never[] = [];

/** Loads one page of a list. */
export default function usePage<Row>(
  queryKey: QueryKey,
  url: string,
  params: object,
  { keepPrevious = false }: PageOptions = {}
) {
  const { data, isPending, isPlaceholderData, error } = useQuery({
    queryKey,
    // These lists grow all the time, so opening one again always asks for new rows.
    staleTime: 0,
    placeholderData: keepPrevious ? keepPreviousData : undefined,
    queryFn: ({ signal }) => fetchPage<Row>(url, params, signal),
  });

  return {
    rows: data?.results ?? NOTHING,
    totalCount: data?.paging.count ?? 0,
    isLoading: isPending,
    /** The rows are still those of the last filter or page. */
    isUpdating: isPlaceholderData,
    error,
  };
}
