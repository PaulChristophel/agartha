import { it, vi, expect, describe, afterEach, beforeEach } from 'vitest';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { runPlaybook, checkMinions, playbookFromPath } from './runPlaybook.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: mocks,
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));

const playbook = {
  id: 12,
  content_version: 3,
  content: '- hosts: all\n',
  archive: null,
  entry: '',
  checksum: 'abcdef0123456789',
  requirements: [],
} as unknown as PlaybookDetail;
const project = { ...playbook, archive: 'UEs=', entry: 'plays/site.yml' };
const options = {
  tgt: 'web*',
  tgtType: 'glob',
  groups: [],
  variables: {},
  tags: '',
  skipTags: '',
  check: false,
};
const FOLDER = '/var/cache/salt/agartha/playbooks';
const BASE = `${FOLDER}/12-v3-abcdef012345`;
const written = { result: true };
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
const sent = () => mocks.post.mock.calls.map((call) => call[1][0]);

describe('runPlaybook', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    jobs = [];
    access.all_minions = true;
    access.all_jobs = true;
    mocks.post.mockReset();
    mocks.get.mockReset().mockImplementation(serve);
  });
  afterEach(() => vi.useRealTimers());

  it('copies the playbook, then runs it where it arrived', async () => {
    answer({ web1: written, web2: written, web3: SILENT });
    answer({ web1: written, web2: { result: false, comment: 'disk full' } });
    answer({ web1: {} });
    const result = await settle(
      runPlaybook(playbook, {
        ...options,
        groups: ['web', 'db', 'web'],
        variables: { who: 'me' },
        tags: 'a,b',
        check: true,
      })
    );

    const [inventory, file, run] = sent();
    expect(inventory).toMatchObject({
      client: 'local_async',
      fun: 'file.manage_file',
      tgt: 'web*',
      arg: [`${FOLDER}/inventory+db+web.ini`],
      kwarg: {
        contents: 'localhost ansible_connection=local\n[db]\nlocalhost\n[web]\nlocalhost\n',
        mode: '0600',
        dir_mode: '0700',
      },
    });
    expect(file).toMatchObject({
      tgt: ['web1', 'web2'],
      arg: [`${BASE}.yml`],
      kwarg: { contents: playbook.content },
    });
    expect(run).toEqual({
      client: 'local_async',
      fun: 'ansible.playbooks',
      tgt: ['web1'],
      tgt_type: 'list',
      arg: [`${BASE}.yml`],
      kwarg: {
        inventory: `${FOLDER}/inventory+db+web.ini`,
        extra_vars: { who: 'me' },
        tags: 'a,b',
        check: true,
        diff: true,
      },
    });
    expect(result).toEqual({
      jid: '3',
      problems: [
        { minion: 'web3', message: 'The minion did not answer.' },
        { minion: 'web2', message: 'disk full' },
      ],
    });
  });

  it('sends a project only to the minions that lack it', async () => {
    answer({ web1: written, web2: written, web3: written });
    answer({ web1: [`${BASE}.zip`], web2: [], web3: SILENT });
    answer({ web2: true, web3: 'Traceback' });
    answer({ web1: ['plays/site.yml'], web2: ['plays/site.yml'] });
    answer({ web1: {}, web2: {} });
    const result = await settle(runPlaybook(project, options));

    const [, check, archive, unzip, run] = sent();
    expect(check).toMatchObject({
      fun: 'file.find',
      arg: [FOLDER],
      kwarg: { name: '12-v3-abcdef012345.zip', type: 'f', size: '2b' },
    });
    expect(archive).toMatchObject({
      fun: 'hashutil.base64_decodefile',
      tgt: ['web2', 'web3'],
      kwarg: { instr: 'UEs=', outfile: `${BASE}.zip` },
    });
    expect(unzip).toMatchObject({ tgt: ['web1', 'web2'], arg: [`${BASE}.zip`, BASE] });
    expect(run).toMatchObject({
      tgt: ['web1', 'web2'],
      arg: [`${BASE}/plays/site.yml`],
      kwarg: { rundir: BASE, inventory: `${FOLDER}/inventory.ini` },
    });
    expect(result.problems).toEqual([{ minion: 'web3', message: 'Traceback' }]);
  });

  it('runs nothing when no minion received the playbook', async () => {
    answer({ web1: SILENT });
    expect((await settle(runPlaybook(playbook, options))).jid).toBeUndefined();
    answer({});
    await expect(settle(runPlaybook(playbook, options))).rejects.toThrow('No minions matched');
    expect(mocks.post).toHaveBeenCalledTimes(2);
  });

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
