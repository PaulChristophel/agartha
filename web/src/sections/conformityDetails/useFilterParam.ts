import { useSearchParams } from 'react-router-dom';

import { type Filter, FILTER_NAMES } from './states.ts';

/** Keeps the filter of a list of states in the address. */
export default function useFilterParam() {
  const [params, setParams] = useSearchParams();
  const filter = FILTER_NAMES.find((name) => name === params.get('filter'));

  const setFilter = (name?: Filter) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      if (name) next.set('filter', name);
      else next.delete('filter');
      return next;
    });

  return [filter, setFilter] as const;
}
