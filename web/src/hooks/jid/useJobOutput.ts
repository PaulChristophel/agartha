import { useQuery, queryOptions } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

type Field = 'return' | 'full_ret';

/** Loads what one minion returned for a job. It is only loaded again if the minion returns again. */
export const jobOutputQuery = (
  jid: string,
  { id, alter_time }: { id: string; alter_time: string | null },
  field: Field
) =>
  queryOptions({
    queryKey: queryKeys.jobs.output(jid, id, field, alter_time),
    queryFn: async ({ signal }) => {
      const { data } = await apiClient.get<Record<Field, unknown>>(
        `/api/v1/salt_return/${encodeURIComponent(jid)}/${encodeURIComponent(id)}`,
        { params: { load_return: field === 'return', load_full_ret: field === 'full_ret' }, signal }
      );
      // Queries can't hold undefined.
      return data[field] ?? null;
    },
    staleTime: Infinity,
  });

export const useJobOutput = (...args: Parameters<typeof jobOutputQuery>) =>
  useQuery(jobOutputQuery(...args));
