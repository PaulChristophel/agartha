import { it, expect, describe } from 'vitest';

import { parseAnsi } from 'src/utils/saltOutput.ts';

import type { RunCommand } from './command.ts';
import { formatReturn, failedMinions } from './formatReturn.ts';

const command: RunCommand = {
  client: 'local',
  async: false,
  batch: '',
  timeout: '',
  tgt: '*',
  tgtType: 'glob',
  fun: 'test.ping',
  args: [],
  kwargs: {},
};

const plain = (change: Partial<RunCommand>, returned: unknown[]) =>
  parseAnsi(formatReturn({ ...command, ...change }, returned))
    .map((segment) => segment.text)
    .join('');

describe('formatReturn', () => {
  it('prints each minion like the nested outputter', () => {
    expect(plain({}, [{ web1: true, web2: { b: [1, 'x', { c: null }], a: 'one\ntwo' } }])).toBe(
      [
        'web1:',
        '    True',
        'web2:',
        '    ----------',
        '    a:',
        '        one',
        '        two',
        '    b:',
        '        - 1',
        '        - x',
        '        |_',
        '          ----------',
        '          c:',
        '              None',
      ].join('\n')
    );
  });

  it('prints nothing for an empty string, like Salt', () => {
    expect(plain({}, [{ web1: { domain: '', os: 'Debian' } }])).toBe(
      ['web1:', '    ----------', '    domain:', '    os:', '        Debian'].join('\n')
    );
  });

  it('merges the returns of a batch and reports an unmatched target', () => {
    expect(plain({ batch: '1', async: true }, [{ web1: true }, { web2: true }])).toBe(
      'web1:\n    True\nweb2:\n    True'
    );
    expect(plain({}, [{}])).toContain('No minions matched the target');
    expect(plain({ batch: '1' }, [])).toContain('No minions matched the target');
  });

  it('prints state runs with a summary, in run order', () => {
    const states = {
      'service_|-nginx_|-nginx_|-running': {
        __run_num__: 1,
        result: false,
        comment: 'Service nginx\nfailed',
        changes: {},
        start_time: '10:00:01.000000',
        duration: 1000,
      },
      'file_|-conf_|-/etc/nginx.conf_|-managed': {
        __run_num__: 0,
        result: true,
        comment: 'File updated',
        changes: { diff: 'New file' },
        start_time: '10:00:00.000000',
        duration: 12,
      },
    };
    expect(plain({ fun: 'state.apply' }, [{ web1: states }])).toBe(
      [
        'web1:',
        '----------',
        '          ID: conf',
        '    Function: file.managed',
        '        Name: /etc/nginx.conf',
        '      Result: True',
        '     Comment: File updated',
        '     Started: 10:00:00.000000',
        '    Duration: 12 ms',
        '     Changes:   ',
        '              ----------',
        '              diff:',
        '                  New file',
        '----------',
        '          ID: nginx',
        '    Function: service.running',
        '      Result: False',
        '     Comment: Service nginx',
        '              failed',
        '     Started: 10:00:01.000000',
        '    Duration: 1000 ms',
        '     Changes:   ',
        '',
        'Summary for web1',
        '------------',
        'Succeeded: 1 (changed=1)',
        'Failed:    1',
        '------------',
        'Total states run:     2',
        'Total run time:   1.012 s',
      ].join('\n')
    );
  });

  it('prints compile errors, job IDs, and wheel returns', () => {
    expect(plain({ fun: 'state.apply' }, [{ web1: ['No matching sls found'] }])).toBe(
      'web1:\n    Data failed to compile:\n----------\n    No matching sls found'
    );
    expect(plain({ async: true }, [{ jid: '2026', minions: ['web1'] }])).toBe(
      'Executed command with job ID: 2026\nminions:\n    - web1'
    );
    expect(
      plain({ client: 'wheel', fun: 'key.list_all' }, [
        { tag: 'salt/wheel/1', data: { success: true, return: { minions: ['web1'] } } },
      ])
    ).toBe('minions:\n    - web1');
  });

  it('removes control sequences from returned text', () => {
    const output = formatReturn(command, [{ web1: '\x1b]0;title\x07\x1b[2Jhi\x1b[31m!' }]);
    expect(output).not.toContain('\x1b[2J');
    expect(output).not.toContain('title');
    expect(output).toContain('hi!');
  });
});

describe('failedMinions', () => {
  const stateRun: RunCommand = { ...command, tgt: '*', fun: 'state.apply' };
  it('finds failed states, errors and minions that did not return', () => {
    expect(
      failedMinions(stateRun, [
        {
          good: { 'pkg_|-a_|-a_|-installed': { result: true, comment: '', changes: {} } },
          bad: { 'pkg_|-b_|-b_|-installed': { result: false, comment: 'no', changes: {} } },
          gone: 'Minion did not return. [No response]',
          broken: "'nope.ping' is not available.",
        },
      ])
    ).toEqual(['bad', 'broken', 'gone']);
  });
  it('looks at each function that ran in one command', () => {
    const answer = {
      good: { 'test.ping': true, 'cmd.run': 'hi' },
      bad: { 'test.ping': true, 'nope.ping': "'nope.ping' is not available." },
    };
    expect(failedMinions({ ...command, fun: 'test.ping,cmd.run' }, [answer])).toEqual(['bad']);
  });
  it('knows nothing about jobs that only started', () => {
    expect(failedMinions({ ...stateRun, async: true }, [{ jid: '1', minions: ['a'] }])).toEqual([]);
  });
});
