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
