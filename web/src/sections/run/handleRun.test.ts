import { it, vi, expect } from 'vitest';

import { handleRun } from './handleRun.ts';
import { command } from '../playbooks/salt.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => true }));

it('explains that a command goes on when a proxy gives up', async () => {
  mocks.post.mockRejectedValue(
    Object.assign(new Error('Request failed'), { status: 504, details: 'upstream request timeout' })
  );
  await expect(handleRun(command({ tgt: '*', fun: 'test.ping' }))).rejects.toThrow('under Jobs');
});

it('names the minions where a state failed', async () => {
  mocks.post.mockResolvedValue({
    data: {
      return: [
        {
          a: { 'file_|-x_|-/x_|-exists': { result: true, comment: '', changes: {} } },
          b: { 'file_|-x_|-/x_|-exists': { result: false, comment: 'no', changes: {} } },
        },
      ],
    },
  });
  const { failed } = await handleRun(command({ tgt: '*', fun: 'state.single' }));
  expect(failed).toEqual(['b']);
});
