import { toTime } from 'src/utils/localTime.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { type PageOptions } from '../usePage.ts';

export interface Event {
  alter_time: string;
  data: Record<string, unknown>;
  id: number;
  master_id: string;
  tag: string;
}

interface QueryParams {
  /** The start of a tag. */
  tag?: string;
  /** The start of a function's name. */
  fun?: string;
  /** Words that the arguments contain. */
  args?: string;
  master_id?: string;
  since?: string;
  until?: string;
  order_by?: string;
  data_query?: string;
}

const useEventPaginated = (
  { tag, fun, args, master_id, since, until, order_by, data_query }: QueryParams,
  page = 1,
  per_page = 10,
  options?: PageOptions
) => {
  const params = {
    tag: tag ? `${tag}*` : undefined,
    fun: fun ? `${fun}*` : undefined,
    args: args || undefined,
    master_id: master_id || undefined,
    since: toTime(since),
    until: toTime(until),
    order_by: order_by || undefined,
    data_query,
    page,
    per_page,
  };
  const { rows, ...rest } = usePage<Event>(
    queryKeys.saltEvents.list(params),
    '/api/v1/salt_event',
    params,
    options
  );
  return { events: rows, ...rest };
};

export default useEventPaginated;
