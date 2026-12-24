import { it, expect, describe } from 'vitest';

import { parseAnsi, formatMinion } from './saltOutput.ts';
import { masterRunOf, runnerRunOf, formatPlaybook, formatProgress } from './playbookOutput.ts';

const plain = (value: unknown) =>
  parseAnsi(formatMinion('web1', value, false))
    .map(({ text }) => text)
    .join('');

const playbook = (hosts: Record<string, unknown>, stats = {}) => ({
  plays: [{ play: { name: 'Demo' }, tasks: [{ task: { name: 'Do it' }, hosts }] }],
  stats,
  retcode: 0,
});

describe('playbook output', () => {
  it('shows tasks, results and the recap', () => {
    const output = plain(
      playbook(
        { localhost: { changed: true, diff: [{ before: 'a\nb\n', after: 'a\nc\n' }] } },
        { localhost: { ok: 1, changed: 1, failures: 0 } }
      )
    );
    expect(output).toMatch(/^web1:\n\nPLAY \[Demo\] \*+\n\nTASK \[Do it\] \*+\n-b\n\+c\nchanged: /);
    expect(output).toContain('localhost : ok=1  changed=1  unreachable=0  failed=0');
  });

  it.each([
    [
      'failures',
      { failed: true, msg: 'broke', stderr: 'why\n' },
      'failed: [localhost]\n    broke\n    why',
    ],
    ['skipped tasks', { skipped: true, changed: false }, 'skipping: [localhost]'],
    ['debug messages', { _ansible_verbose_always: true, msg: 'hi' }, 'ok: [localhost]\n    hi'],
    [
      'debug variables',
      { _ansible_verbose_always: true, action: 'debug', changed: false, port: 80 },
      'ok: [localhost]\n    port: 80',
    ],
    [
      'loops',
      { results: [{ item: 'a', changed: true }, { item: 'b' }] },
      'changed: [localhost] => (item=a)\nok: [localhost] => (item=b)',
    ],
  ])('shows %s', (_name, result, expected) => {
    expect(plain(playbook({ localhost: result }))).toContain(expected);
  });

  it('explains plays that ran nothing', () => {
    expect(plain({ plays: [{ play: { name: 'Web' }, tasks: [] }], stats: {} })).toContain(
      'Nothing ran.'
    );
  });

  it('drops terminal control sequences', () => {
    expect(plain(playbook({ localhost: { failed: true, msg: '\x1b[2Jtext' } }))).toContain(
      '    text'
    );
  });
});

describe('runs from the Salt master', () => {
  const masterRun = (result: unknown) => ({
    fun: 'runner.salt.cmd',
    fun_args: ['cmd.run_all', '# Agartha playbook 12 version 3\nrest', { stdin: 'secret' }],
    return: result,
  });

  it('shows the playbook that ran', () => {
    const value = masterRun({
      retcode: 0,
      stderr: 'a warning',
      stdout: JSON.stringify(playbook({ web1: { changed: true } })),
    });
    expect(masterRunOf(value)).toMatchObject({ id: '12', version: '3' });
    expect(plain(value)).toContain('changed: [web1]');
    expect(plain(value)).not.toContain('a warning');
  });

  it('shows why nothing ran, without the script and its input', () => {
    expect(plain(masterRun({ retcode: 1, stderr: 'no locale', stdout: '' }))).toBe(
      'web1:\n    no locale'
    );
    expect(plain(masterRun('Exception'))).toBe('web1:\n    Exception');
  });

  it('leaves other commands on the master alone', () => {
    expect(masterRunOf({ fun: 'runner.salt.cmd', fun_args: ['test.ping'] })).toBeNull();
    expect(masterRunOf([])).toBeNull();
  });
});

it('formats progress without terminal control sequences', () => {
  const text = parseAnsi(formatProgress(['PLAY [Web]', 'TASK [a\x1b[2Jb]', 'ok: [web1]']))
    .map((part) => part.text)
    .join('');
  expect(text).toMatch(/^PLAY \[Web\] \*+\n\nTASK \[ab\] \*+\nok: \[web1\]$/);
});

it('reads the ID of a run, which older jobs lack', () => {
  const job = (first: string) => ({ fun: 'runner.salt.cmd', fun_args: ['cmd.run_all', first] });
  expect(masterRunOf(job('# Agartha playbook 4 version 2 run ab12\nx'))).toMatchObject({
    id: '4',
    run: 'ab12',
  });
  expect(masterRunOf(job('# Agartha playbook 4 version 2\nx'))?.run).toBeUndefined();
  expect(masterRunOf(job('# Agartha stop run ab12\nx'))).toBeNull();
});

it('recognizes what Agartha runs on a runner', () => {
  const load = (script: string) => ({ fun: 'cmd.run_all', arg: [script] });
  expect(runnerRunOf(load('# Agartha playbook 4 version 2 run ab12\nx'))).toEqual({
    playbook: { id: '4', version: '2' },
    adHoc: false,
    run: 'ab12',
  });
  expect(runnerRunOf(load('# Agartha ad hoc command run cd34\nx'))).toEqual({
    playbook: null,
    adHoc: true,
    run: 'cd34',
  });
  expect(runnerRunOf(load('# Agartha connection test run ef56\nx'))?.adHoc).toBe(false);
  expect(runnerRunOf(load('echo hi'))).toBeNull();
});

it('says why gathering facts failed, and what helps if Python is too old', () => {
  const show = (module: object) => {
    const setup = { failed: true, msg: 'Modules failed.', failed_modules: { setup: module } };
    const plays = [{ play: { name: 'x' }, tasks: [{ task: {}, hosts: { web1: setup } }] }];
    return parseAnsi(formatPlaybook('web1', { plays, stats: {} }))
      .map((part) => part.text)
      .join('');
  };
  const old = show({
    msg: 'No start of json char found',
    module_stderr: 'SyntaxError: future feature annotations is not defined',
  });
  expect(old).toContain('setup:\n    No start of json char found\n    SyntaxError: future');
  expect(old).toContain('set the variable ansible_python_interpreter');
  expect(show({ msg: 'disk full' })).toContain('disk full');
  expect(show({ msg: 'disk full' })).not.toContain('ansible_python_interpreter');
});
