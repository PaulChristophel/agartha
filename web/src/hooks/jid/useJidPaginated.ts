import { toTime } from 'src/utils/localTime.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { type PageOptions } from '../usePage.ts';

export interface JobSummary {
  fun?: string;
  /** One line of text, shortened and without secrets. */
  arguments?: string;
  user?: string;
  /** Only the first few targets if they are a list. */
  tgt?: string | string[];
  tgt_type?: string;
  /** How many targets a list has. */
  tgt_count?: number;
}

export interface Job {
  jid: string;
  alter_time: string;
  /** Null unless the request asks for it. */
  load: JobSummary | null;
}

interface QueryParams {
  /** The start of a job ID. */
  filter?: string;
  /** The start of a function's name. */
  fun?: string;
  /** Words that the arguments contain. */
  args?: string;
  load_summary?: boolean;
  since?: string;
  until?: string;
  order_by?: string;
  load_query?: string;
}

const useJidPaginated = (
  { filter, fun, args, load_summary, since, until, order_by, load_query }: QueryParams,
  page = 1,
  per_page = 10,
  options?: PageOptions
) => {
  const params = {
    jid: filter ? `${filter}*` : undefined,
    fun: fun ? `${fun}*` : undefined,
    args: args || undefined,
    load_summary,
    since: toTime(since),
    until: toTime(until),
    order_by: order_by || undefined,
    load_query,
    page,
    per_page,
  };
  const { rows, ...rest } = usePage<Job>(
    queryKeys.jids.list(params),
    '/api/v1/jid',
    params,
    options
  );
  return { jids: rows, ...rest };
};

export default useJidPaginated;
