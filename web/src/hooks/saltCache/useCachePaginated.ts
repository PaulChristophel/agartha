import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { type PageOptions } from '../usePage.ts';

export interface Cache {
  alter_time: string;
  id: string;
  bank: string;
  psql_key: string;
}

/** Both may contain wildcards. */
interface QueryParams {
  bank?: string;
  key?: string;
}

const useCachePaginated = (
  { bank, key }: QueryParams,
  page = 1,
  per_page = 10,
  options?: PageOptions
) => {
  const params = { bank: bank || undefined, key: key || undefined, page, per_page };
  const { rows, ...rest } = usePage<Cache>(
    queryKeys.saltCache.list(params),
    '/api/v1/salt_cache',
    params,
    options
  );
  return { caches: rows, ...rest };
};

export default useCachePaginated;
