import { toTime } from 'src/utils/localTime.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { fetchRows, type PageOptions } from '../usePage.ts';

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
  /** Whether the job ran through salt-ssh. */
  salt_ssh?: boolean;
}

export interface Job {
  jid: string;
  alter_time: string;
  /** Null unless the request asks for it. */
  load: JobSummary | null;
}

export interface QueryParams {
  /** The start of a job ID. */
  filter?: string;
  /** The start of a function's name. */
  fun?: string;
  /** Words that the arguments contain. */
  args?: string;
  /** Only ssh, for the jobs of salt-ssh. */
  client?: string;
  load_summary?: boolean;
  since?: string;
  until?: string;
  order_by?: string;
  load_query?: string;
}

const URL = '/api/v1/jid';

const toParams = (query: QueryParams) => ({
  jid: query.filter ? `${query.filter}*` : undefined,
  fun: query.fun ? `${query.fun}*` : undefined,
  args: query.args || undefined,
  client: query.client || undefined,
  load_summary: query.load_summary,
  since: toTime(query.since),
  until: toTime(query.until),
  order_by: query.order_by || undefined,
  load_query: query.load_query,
});

const useJidPaginated = (query: QueryParams, page = 1, per_page = 10, options?: PageOptions) => {
  const params = { ...toParams(query), page, per_page };
  const { rows, ...rest } = usePage<Job>(queryKeys.jids.list(params), URL, params, options);
  return { jids: rows, ...rest };
};

export const fetchJobs = (query: QueryParams) => fetchRows<Job>(URL, toParams(query));

export default useJidPaginated;
