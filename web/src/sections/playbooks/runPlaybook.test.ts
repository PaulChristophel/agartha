import { it, vi, expect, describe, beforeEach } from 'vitest';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { runPlaybook, checkMinions, playbookFromPath } from './runPlaybook.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: { post: mocks.post }, isApiError: () => false }));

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
const answer = (value: unknown) => mocks.post.mockResolvedValueOnce({ data: { return: [value] } });
const sent = () => mocks.post.mock.calls.map((call) => call[1][0]);

describe('runPlaybook', () => {
  beforeEach(() => mocks.post.mockReset());

  it('copies the playbook, then runs it where it arrived', async () => {
    answer({ web1: written, web2: written, web3: false });
    answer({ web1: written, web2: { result: false, comment: 'disk full' } });
    answer({ jid: '1', minions: ['web1'] });
    const result = await runPlaybook(playbook, {
      ...options,
      groups: ['web', 'db', 'web'],
      variables: { who: 'me' },
      tags: 'a,b',
      check: true,
    });

    const [inventory, file, run] = sent();
    expect(inventory).toMatchObject({
      client: 'local',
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
      jid: '1',
      problems: [
        { minion: 'web3', message: 'The minion did not answer.' },
        { minion: 'web2', message: 'disk full' },
      ],
    });
  });

  it('sends a project only to the minions that lack it', async () => {
    answer({ web1: written, web2: written, web3: written });
    answer({ web1: [`${BASE}.zip`], web2: [], web3: false });
    answer({ web2: true, web3: 'Traceback' });
    answer({ web1: ['plays/site.yml'], web2: ['plays/site.yml'] });
    answer({ jid: '1' });
    const result = await runPlaybook(project, options);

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
    answer({ web1: false });
    expect((await runPlaybook(playbook, options)).jid).toBeUndefined();
    answer({});
    await expect(runPlaybook(playbook, options)).rejects.toThrow('No minions matched');
    expect(mocks.post).toHaveBeenCalledTimes(2);
  });

  it('tells which minions can run playbooks', async () => {
    answer({ b: [], a: ['ansible.playbooks'], c: false });
    expect(await checkMinions('*', 'glob')).toEqual({ able: ['a'], unable: ['b'], silent: ['c'] });
  });

  it('recognizes the playbook in a path', () => {
    const found = { id: '12', version: '3' };
    expect(playbookFromPath(`${BASE}.yml`)).toEqual(found);
    expect(playbookFromPath(`${BASE}/plays/site.yml`)).toEqual(found);
    expect(playbookFromPath('/srv/12-v3-abcdef012345.yml')).toBeNull();
    expect(playbookFromPath(['x'])).toBeNull();
  });
});
