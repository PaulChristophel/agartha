import { useSearchParams } from 'react-router-dom';
import { useRef, useState, useEffect } from 'react';

import { usePreferences } from 'src/api/preferences.ts';

import useDebounce from './useDebounce.ts';

/**
 * Keeps the filters, page and order of a list in the address, so that links, reloads and the Back
 * button work. Filters that people type are applied after a pause, without adding to the history.
 */
export default function useListFilters<Name extends string>(
  typedNames: readonly Name[],
  defaultLimit = 25
) {
  const { rows_per_page: preferredRows } = usePreferences();
  const [params, setParams] = useSearchParams();

  const update = (values: Record<string, string>, replace = false) =>
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        // Another filter, order or page size makes the open page meaningless.
        if (!('page' in values)) next.delete('page');
        Object.entries(values).forEach(([name, value]) => {
          if (value) next.set(name, value);
          else next.delete(name);
        });
        return next;
      },
      { replace }
    );

  // The typed filters are handled together as text, so that they can be compared and debounced.
  const read = (from: URLSearchParams) =>
    JSON.stringify(Object.fromEntries(typedNames.map((name) => [name, from.get(name) ?? ''])));
  const applied = read(params);
  const [draft, setDraft] = useState(applied);
  const wanted = useDebounce(draft, 300);
  const written = useRef(applied);
  useEffect(() => {
    if (wanted === written.current) return;
    written.current = wanted;
    update(JSON.parse(wanted) as Record<Name, string>, true);
    // Only typing changes the address here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wanted]);
  useEffect(() => {
    if (applied === written.current) return;
    // The filters changed by other means than typing, such as the Back button.
    written.current = applied;
    setDraft(applied);
  }, [applied]);

  const typed = JSON.parse(draft) as Record<Name, string>;

  return {
    /** The filters that apply now. */
    get: (name: string) => params.get(name) ?? '',
    /** What the text fields show. */
    typed,
    type: (name: Name, value: string) => setDraft(JSON.stringify({ ...typed, [name]: value })),
    set: (name: string, value: string) => update({ [name]: value }),
    /** Changes several at once. Setting them one by one would lose all but the last. */
    setAll: (values: Record<string, string>) => update(values),
    isFiltered: [...params.keys()].some((name) => !['page', 'limit', 'order_by'].includes(name)),
    clear: () => {
      const empty = read(new URLSearchParams());
      written.current = empty;
      setDraft(empty);
      setParams((current) => {
        const next = new URLSearchParams();
        ['limit', 'order_by'].forEach((name) => {
          const value = current.get(name);
          if (value) next.set(name, value);
        });
        return next;
      });
    },
    page: Math.max(1, Math.floor(Number(params.get('page'))) || 1),
    limit: Math.max(1, Math.floor(Number(params.get('limit'))) || preferredRows || defaultLimit),
    orderBy: params.get('order_by') ?? '',
  };
}

export type ListFilters<Name extends string = string> = ReturnType<typeof useListFilters<Name>>;
