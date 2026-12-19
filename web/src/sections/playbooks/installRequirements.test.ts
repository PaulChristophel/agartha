import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { requirementsScript, installRequirements } from './installRequirements.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: mocks,
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));

const playbook = {
  entry: 'plays/site.yml',
  requirements: [
    { file: 'requirements.yml', type: 'role' },
    { file: 'requirements.yml', type: 'collection' },
  ],
} as PlaybookDetail;
const httpError = (status: number) => Object.assign(new Error('failed'), { status });

describe('installRequirements', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    mocks.post.mockReset().mockResolvedValue({ data: { return: [{ jid: '7' }] } });
    mocks.get.mockReset();
  });
  afterEach(() => vi.useRealTimers());

  it('installs next to the playbook', () => {
    const script = requirementsScript(playbook);
    expect(script).toContain(
      "ansible-galaxy role install -r 'requirements.yml' -p 'plays/roles' </dev/null\n" +
        "ansible-galaxy collection install -r 'requirements.yml' -p 'plays/collections' </dev/null\n" +
        "touch 'plays/.agartha-requirements'"
    );
    expect(requirementsScript({ ...playbook, entry: 'site.yml' })).toContain("-p './roles'");
  });

  it('waits for the minions and reports those that failed', async () => {
    const done = { id: 'a', return: { retcode: 0 } };
    mocks.get
      .mockRejectedValueOnce(httpError(404))
      .mockResolvedValueOnce({ data: { returns: [done] } })
      .mockResolvedValueOnce({
        data: {
          returns: [
            done,
            {
              id: 'b',
              return: { retcode: 1, stderr: '[WARNING]: old\n[ERROR]: no route', stdout: 'x' },
            },
          ],
        },
      });
    const result = installRequirements(playbook, '/base', ['a', 'b']);
    await vi.advanceTimersByTimeAsync(9_000);
    expect(await result).toEqual({
      ready: ['a'],
      problems: [
        { minion: 'b', message: 'The requirements can’t be installed: [ERROR]: no route' },
      ],
    });
    expect(mocks.post.mock.calls[0][1][0]).toMatchObject({
      client: 'local_async',
      fun: 'cmd.run_all',
      tgt: ['a', 'b'],
      kwarg: { cwd: '/base', python_shell: true },
    });
  });

  it('gives up on minions that never answer', async () => {
    mocks.get.mockResolvedValue({ data: { returns: [] } });
    const result = installRequirements(playbook, '/base', ['a']);
    await vi.advanceTimersByTimeAsync(16 * 60_000);
    expect((await result).problems[0].message).toContain('not installed in time (job 7)');
  });

  it('stops when the job can’t be read', async () => {
    mocks.get.mockRejectedValue(httpError(403));
    const result = expect(installRequirements(playbook, '/base', ['a'])).rejects.toThrow('failed');
    await vi.advanceTimersByTimeAsync(3_000);
    await result;
  });
});
