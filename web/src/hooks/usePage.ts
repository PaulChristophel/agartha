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
  /** Loads the rows again after this many milliseconds, while the page is in front. */
  interval?: number | false;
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

/** The most rows that the API returns at once. */
const MAX_LIMIT = 1000;

/** The most rows of an export, since these lists can have millions. */
export const MAX_EXPORT = 10_000;

/** Loads the rows of all pages up to that limit, one page after the other. */
export async function fetchRows<Row>(
  url: string,
  params: { until?: string; [name: string]: unknown }
): Promise<Row[]> {
  // New rows would move the others to later pages in the meantime.
  const until = params.until ?? new Date().toISOString();
  const rows: Row[] = [];
  for (let page = 1; page * MAX_LIMIT <= MAX_EXPORT; page += 1) {
    const { results, paging } = await fetchPage<Row>(url, {
      ...params,
      until,
      page,
      per_page: MAX_LIMIT,
    });
    rows.push(...results);
    if (page >= paging.num_pages) break;
  }
  return rows;
}

// The same list each time, so that effects that depend on it don’t run again and again.
const NOTHING: never[] = [];

/** Loads one page of a list. */
export default function usePage<Row>(
  queryKey: QueryKey,
  url: string,
  params: object,
  { keepPrevious = false, interval = false }: PageOptions = {}
) {
  const { data, isPending, isPlaceholderData, isFetching, dataUpdatedAt, error, refetch } =
    useQuery({
      queryKey,
      // These lists grow all the time, so opening one again always asks for new rows.
      staleTime: 0,
      refetchInterval: interval,
      placeholderData: keepPrevious ? keepPreviousData : undefined,
      queryFn: ({ signal }) => fetchPage<Row>(url, params, signal),
    });

  return {
    rows: data?.results ?? NOTHING,
    totalCount: data?.paging.count ?? 0,
    isLoading: isPending,
    /** The rows are still those of the last filter or page. */
    isUpdating: isPlaceholderData,
    /** What the refresh controls need. */
    refreshing: {
      updatedAt: dataUpdatedAt,
      isRefreshing: isFetching,
      onRefresh: () => void refetch(),
    },
    error,
  };
}
