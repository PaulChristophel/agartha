import { it, vi, expect, describe, beforeEach } from 'vitest';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { runPlaybook, checkMinions, playbookFromPath } from './runPlaybook.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: { post: mocks.post }, isApiError: () => false }));

const playbook = {
  id: 12,
  content_version: 3,
  content: '- hosts: all\n',
  checksum: 'abcdef0123456789',
} as PlaybookDetail;
const options = {
  tgt: 'web*',
  tgtType: 'glob',
  variables: {},
  tags: '',
  skipTags: '',
  check: false,
};
const answer = (value: unknown) => mocks.post.mockResolvedValueOnce({ data: { return: [value] } });
const sent = (call: number) => mocks.post.mock.calls[call][1][0];

describe('runPlaybook', () => {
  beforeEach(() => mocks.post.mockReset());

  it('copies the playbook, then runs it where it arrived', async () => {
    answer({ web1: { result: true }, web2: { result: false, comment: 'disk full' }, web3: false });
    answer({ jid: '1', minions: ['web1'] });
    const result = await runPlaybook(playbook, {
      ...options,
      variables: { who: 'me' },
      tags: 'a,b',
      check: true,
    });

    const path = '/var/cache/salt/agartha/playbooks/12-v3-abcdef012345.yml';
    expect(sent(0)).toMatchObject({
      client: 'local',
      fun: 'file.manage_file',
      tgt: 'web*',
      arg: [path],
      kwarg: { contents: playbook.content, mode: '0600', dir_mode: '0700' },
    });
    expect(sent(1)).toEqual({
      client: 'local_async',
      fun: 'ansible.playbooks',
      tgt: ['web1'],
      tgt_type: 'list',
      arg: [path],
      kwarg: {
        inventory: 'localhost,',
        playbook_kwargs: { connection: 'local' },
        extra_vars: { who: 'me' },
        tags: 'a,b',
        check: true,
        diff: true,
      },
    });
    expect(result).toEqual({
      jid: '1',
      problems: [
        { minion: 'web2', message: 'disk full' },
        { minion: 'web3', message: 'The minion did not answer.' },
      ],
    });
    expect(playbookFromPath(path)).toEqual({ id: '12', version: '3' });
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
    expect(await checkMinions('*', 'glob')).toEqual({ able: ['a'], unable: ['b', 'c'] });
  });

  it('ignores paths that Agartha did not make', () => {
    expect(playbookFromPath('/srv/12-v3-abcdef012345.yml')).toBeNull();
    expect(playbookFromPath(['x'])).toBeNull();
  });
});
