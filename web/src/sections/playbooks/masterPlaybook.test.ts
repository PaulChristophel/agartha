import { it, vi, expect, describe, beforeEach } from 'vitest';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { runFromMaster } from './masterPlaybook.ts';

const mocks = vi.hoisted(() => ({ ask: vi.fn(), start: vi.fn() }));
vi.mock('./salt.ts', async (original) => ({ ...(await original<object>()), ...mocks }));
vi.mock('src/api/client.ts', () => ({
  apiClient: {},
  isApiError: (error: unknown) => error instanceof Error && 'status' in error,
}));

const playbook = {
  id: 12,
  content_version: 3,
  content: '- hosts: all\n',
  archive: null,
  entry: '',
  requirements: [],
} as unknown as PlaybookDetail;
const options = {
  tgt: 'web*',
  tgtType: 'glob',
  groups: ['web', 'db', 'web'],
  variables: { who: "it's {{ me }}" },
  tags: 'a,b',
  skipTags: '',
  check: true,
};

describe('runFromMaster', () => {
  beforeEach(() => {
    mocks.ask.mockReset().mockResolvedValue({ web2: false, web1: true });
    mocks.start.mockReset().mockResolvedValue({ jid: '7', minions: [] });
  });

  it('runs one job on the master for the minions that are up', async () => {
    expect(await runFromMaster(playbook, options)).toEqual({
      jid: '7',
      problems: [{ minion: 'web2', message: 'The minion did not answer.' }],
    });
    const [{ client, fun, args, kwargs }] = mocks.start.mock.calls[0];
    expect([client, fun, args[0]]).toEqual(['runner', 'salt.cmd', 'cmd.run_all']);
    expect(args[1]).toMatch(/^# Agartha playbook 12 version 3\n/);
    // What users enter must not become part of the script.
    expect(args[1]).not.toContain('{{');
    expect(JSON.parse(kwargs.stdin)).toEqual({
      check: true,
      tags: 'a,b',
      'skip-tags': '',
      variables: options.variables,
      inventory: {
        all: {
          hosts: { web1: {} },
          vars: { ansible_connection: 'community.general.saltstack' },
          children: { db: { hosts: { web1: {} } }, web: { hosts: { web1: {} } } },
        },
      },
      requirements: [],
      entry: 'playbook.yml',
      content: playbook.content,
      archive: null,
    });
  });

  it('keeps single quotes out of the program, which the shell quotes with them', async () => {
    await runFromMaster(playbook, options);
    const script: string = mocks.start.mock.calls[0][0].args[1];
    expect(script.split("exec python3 -c '")[1].indexOf("'")).toBe(
      script.split("exec python3 -c '")[1].length - 1
    );
  });

  it('sends a project with its archive', async () => {
    const project = { ...playbook, archive: 'UEs=', entry: 'plays/site.yml' };
    await runFromMaster(project, options);
    expect(JSON.parse(mocks.start.mock.calls[0][0].kwargs.stdin)).toMatchObject({
      entry: 'plays/site.yml',
      content: '',
      archive: 'UEs=',
    });
  });

  it('starts nothing without minions and explains missing permissions', async () => {
    mocks.ask.mockResolvedValueOnce({ web1: false });
    expect((await runFromMaster(playbook, options)).jid).toBeUndefined();
    mocks.ask.mockResolvedValueOnce({});
    await expect(runFromMaster(playbook, options)).rejects.toThrow('No minions matched');
    expect(mocks.start).not.toHaveBeenCalled();
    mocks.start.mockRejectedValueOnce(Object.assign(new Error('no'), { status: 401 }));
    await expect(runFromMaster(playbook, options)).rejects.toThrow('Your Salt permissions');
  });
});
