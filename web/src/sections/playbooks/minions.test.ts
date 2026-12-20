import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';

import { checkMinions, playbookFromPath } from './minions.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: mocks,
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));

const BASE = '/var/cache/salt/agartha/playbooks/12-v3-abcdef012345';
const httpError = (status: number) => Object.assign(new Error('failed'), { status });

// Each command becomes a job. Minions with the answer SILENT are down.
const SILENT = Symbol('silent');
let jobs: Record<string, unknown>[] = [];
const answer = (value: Record<string, unknown>) => {
  jobs.push(value);
  const started = { jid: String(jobs.length), minions: Object.keys(value) };
  mocks.post.mockResolvedValueOnce({ data: { return: [started.minions.length ? started : {}] } });
};
const access = { all_minions: true, all_jobs: true, targets: [] as string[] };
function serve(url: string, options?: { params: Record<string, number | string> }) {
  if (url.endsWith('salt_access')) return Promise.resolve({ data: access });
  const { jid, page = 1, per_page: size } = options?.params ?? {};
  const all = Object.entries(jobs[Number(jid) - 1])
    .filter(([, value]) => value !== SILENT)
    .map(([id, value]) => ({ id, return: value }));
  if (all.length === 0) return Promise.reject(httpError(404));
  const from = (Number(page) - 1) * Number(size);
  return Promise.resolve({
    data: { results: all.slice(from, from + Number(size)), paging: { count: all.length } },
  });
}
/** Lets the time pass that the code waits for. */
async function settle<T>(promise: Promise<T>): Promise<T> {
  promise.catch(() => undefined);
  await vi.advanceTimersByTimeAsync(10 * 60_000);
  return promise;
}

describe('minions', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    jobs = [];
    access.all_minions = true;
    access.all_jobs = true;
    mocks.post.mockReset();
    mocks.get.mockReset().mockImplementation(serve);
  });
  afterEach(() => vi.useRealTimers());

  it('tells which minions can run playbooks', async () => {
    answer({ b: [], a: ['ansible.playbooks'], c: SILENT });
    expect(await settle(checkMinions('*', 'glob'))).toEqual({
      able: ['a'],
      unable: ['b'],
      silent: ['c'],
    });
  });

  it('reads the results of many minions and outlasts a short outage', async () => {
    const minions = Array.from({ length: 23 }, (_, index) => `m${index + 10}`);
    answer(Object.fromEntries(minions.map((id) => [id, ['ansible.playbooks']])));
    mocks.get.mockRejectedValueOnce(httpError(502));
    const { able } = await settle(checkMinions('*', 'glob'));
    expect(able).toEqual(minions);
  });

  it('explains when the user can’t see results', async () => {
    access.all_minions = false;
    access.all_jobs = false;
    answer({ a: SILENT });
    await expect(settle(checkMinions('*', 'glob'))).rejects.toThrow('Your Salt permissions');
  });

  it('recognizes the playbook in a path', () => {
    const found = { id: '12', version: '3' };
    expect(playbookFromPath(`${BASE}.yml`)).toEqual(found);
    expect(playbookFromPath(`${BASE}/plays/site.yml`)).toEqual(found);
    expect(playbookFromPath('/srv/12-v3-abcdef012345.yml')).toBeNull();
    expect(playbookFromPath(['x'])).toBeNull();
  });
});
