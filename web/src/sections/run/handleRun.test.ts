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

it('shows why Salt refused a command, and nothing else', async () => {
  const message = 'Salt doesn’t allow the client "wheel".';
  mocks.post.mockRejectedValue(
    Object.assign(new Error('Request failed'), { status: 400, details: { code: 400, message } })
  );
  await expect(handleRun(command({ tgt: '*', fun: 'test.ping' }))).rejects.toThrow(
    new Error(message)
  );
});

it('links to the job of salt-ssh and names the hosts where it failed', async () => {
  mocks.post.mockResolvedValue({
    headers: { 'x-salt-jid': '20270101000000000001' },
    data: {
      return: [
        {
          works: { return: 'Debian', retcode: 0, jid: '1' },
          down: { _error: 'Failed', stderr: 'refused', return: 'refused', retcode: 255, jid: '1' },
          broken: ['Rendering SLS failed'],
        },
      ],
    },
  });
  const ran = await handleRun(command({ client: 'ssh', tgt: '*', fun: 'grains.get' }));
  expect(ran.jid).toBe('20270101000000000001');
  expect(ran.failed).toEqual(['broken', 'down']);
  expect(ran.output).toContain('Debian');
  expect(ran.output).not.toContain('retcode');
});
