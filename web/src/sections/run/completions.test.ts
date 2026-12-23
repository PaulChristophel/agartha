import { it, vi, expect } from 'vitest';

import { fetchCompletions } from './completions.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', async (load) => ({
  ...(await load<object>()),
  apiClient: { get: mocks.get },
}));

it('completes minions beyond the first page, even without functions', async () => {
  mocks.get.mockImplementation((url: string, { params }: { params: { page: number } }) =>
    url === '/api/v1/salt_minion'
      ? Promise.resolve({
          data: {
            results: [{ minion_id: `web${params.page}` }],
            paging: { num_pages: 3, count: 3 },
          },
        })
      : Promise.reject(new Error('Database error'))
  );
  expect(await fetchCompletions()).toEqual({ minions: ['web1', 'web2', 'web3'], functions: [] });
});

it('offers functions that ran in one command the way they can run again', async () => {
  mocks.get.mockImplementation((url: string) =>
    Promise.resolve({
      data: {
        results: url === '/api/v1/salt_minion' ? [] : ['{state.sls,cmd.run}', 'test.ping'],
        paging: { num_pages: 1, count: 2 },
      },
    })
  );
  expect((await fetchCompletions()).functions).toEqual(['state.sls,cmd.run', 'test.ping']);
});
