import { toTime } from 'src/utils/localTime.ts';

import { queryKeys } from 'src/api/queryKeys.ts';

import usePage, { fetchRows, type PageOptions } from '../usePage.ts';

export interface Return {
  alter_time: string;
  full_ret: Record<string, unknown>;
  fun: string;
  /** One line of text, if asked for: shortened and without secrets. */
  arguments?: string;
  id: string;
  jid: string;
  return: Record<string, unknown>;
  success: boolean;
}

export interface QueryParams {
  /** The start of a minion ID. */
  id?: string;
  /** A whole minion ID, for the returns of that minion only. */
  minion?: string;
  jid?: string;
  fun?: string;
  /** Words that the arguments contain. */
  args?: string;
  success?: boolean;
  load_return?: boolean;
  load_full_ret?: boolean;
  load_arguments?: boolean;
  since?: string;
  until?: string;
  order_by?: string;
  return_query?: string;
}

const startsWith = (text?: string) => (text ? `${text}*` : undefined);

const URL = '/api/v1/salt_return';

const toParams = ({
  id,
  minion,
  jid,
  fun,
  args,
  since,
  until,
  order_by,
  ...others
}: QueryParams) => ({
  ...others,
  id: minion || startsWith(id),
  jid: startsWith(jid),
  fun: startsWith(fun),
  args: args || undefined,
  since: toTime(since),
  until: toTime(until),
  order_by: order_by || undefined,
});

const useReturnPaginated = (query: QueryParams, page = 1, per_page = 10, options?: PageOptions) => {
  const params = { ...toParams(query), page, per_page };
  const { rows, ...rest } = usePage<Return>(
    queryKeys.saltReturns.list(params),
    URL,
    params,
    options
  );
  return { returns: rows, ...rest };
};

export const fetchReturns = (query: QueryParams) => fetchRows<Return>(URL, toParams(query));

export default useReturnPaginated;
