import { fetchPage } from 'src/hooks/usePage.ts';
import { fetchAllMinions } from 'src/hooks/saltMinion/useMinionPaginated.ts';

import { runnableFunction } from 'src/utils/saltFunctions.ts';

/** The minions and functions that the command line completes. Those that fail to load are left out. */
export async function fetchCompletions(): Promise<{ minions: string[]; functions: string[] }> {
  const [minions, functions] = await Promise.allSettled([
    fetchAllMinions({}),
    fetchPage<string>('/api/v1/salt_return/fun', { page: 1, per_page: 1000 }),
  ]);
  return {
    minions: minions.status === 'fulfilled' ? minions.value.map((row) => row.minion_id) : [],
    functions:
      functions.status === 'fulfilled' ? functions.value.results.map(runnableFunction) : [],
  };
}
