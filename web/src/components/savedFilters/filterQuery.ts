/** What the address of a list holds besides its filters. */
const NOT_SAVED = ['page', 'limit'];
const TIMES = ['since', 'until'];

/** Writes the filters and the order of a list as they are saved. The same ones always look the same. */
export function filterQuery(params: URLSearchParams, withTimes = true): string {
  const kept = [...params].filter(
    ([name, value]) => value && !NOT_SAVED.includes(name) && (withTimes || !TIMES.includes(name))
  );
  return new URLSearchParams(kept.sort(([a], [b]) => a.localeCompare(b))).toString();
}

export const hasFilters = (query: string) =>
  [...new URLSearchParams(query).keys()].some((name) => name !== 'order_by');

export const hasTimes = (params: URLSearchParams) => TIMES.some((name) => params.get(name));

/** The address with saved filters instead of the current ones. The number of rows stays. */
export function applyFilter(query: string, current: URLSearchParams): URLSearchParams {
  const next = new URLSearchParams(query);
  const limit = current.get('limit');
  if (limit) next.set('limit', limit);
  return next;
}
