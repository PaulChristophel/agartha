import { toTime } from 'src/utils/localTime.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { fetchPage, type PageOptions } from '../usePage.ts';

export interface Minion {
  alter_time: string;
  /** Only the values that the request asks for. */
  grains?: Record<string, unknown> | null;
  pillar?: Record<string, unknown> | null;
  /** Whether Salt doesn't let the user read the pillar. Its values are null then. */
  pillar_hidden?: boolean;
  id: string;
  minion_id: string;
}

export interface MinionQuery {
  /** The start of a minion ID. */
  minion_id?: string;
  jsonpath_grains?: string;
  jsonpath_grains_filter?: string;
  jsonpath_pillar?: string;
  jsonpath_pillar_filter?: string;
  since?: string;
  until?: string;
  order_by?: string;
}

const URL = '/api/v1/salt_minion';

/** The most rows that the API returns at once. */
const MAX_LIMIT = 1000;

const toParams = (query: MinionQuery, page: number, per_page: number) => ({
  minion_id: query.minion_id ? `${query.minion_id}*` : undefined,
  jsonpath_grains: query.jsonpath_grains || undefined,
  jsonpath_grains_filter: query.jsonpath_grains_filter || undefined,
  jsonpath_pillar: query.jsonpath_pillar || undefined,
  jsonpath_pillar_filter: query.jsonpath_pillar_filter || undefined,
  since: toTime(query.since),
  until: toTime(query.until),
  order_by: query.order_by || undefined,
  page,
  per_page,
});

const useMinionPaginated = (query: MinionQuery, page = 1, per_page = 10, options?: PageOptions) => {
  const params = toParams(query, page, per_page);
  const { rows, ...rest } = usePage<Minion>(
    queryKeys.saltMinions.list(params),
    URL,
    params,
    options
  );
  return { minions: rows, ...rest };
};

export async function fetchAllMinions(query: MinionQuery): Promise<Minion[]> {
  const first = await fetchPage<Minion>(URL, toParams(query, 1, MAX_LIMIT));
  const rest = await Promise.all(
    Array.from({ length: Math.max(0, first.paging.num_pages - 1) }, (_, index) =>
      fetchPage<Minion>(URL, toParams(query, index + 2, MAX_LIMIT))
    )
  );
  return [first, ...rest].flatMap((page) => page.results);
}

export default useMinionPaginated;
