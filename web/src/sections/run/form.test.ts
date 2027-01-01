import { it, expect, describe, afterEach } from 'vitest';

import { parseCommandLine } from './cli.ts';
import { isTargetLost } from './longTarget.ts';
import { runPath, readForm, writeForm } from './form.ts';
import { supportsTest, type RunCommand } from './command.ts';

const command = (change: Partial<RunCommand>): RunCommand => ({
  client: 'local',
  async: false,
  batch: '',
  timeout: '',
  tgt: '*',
  tgtType: 'glob',
  fun: 'state.apply',
  args: [],
  kwargs: {},
  ...change,
});

const paramsOf = (value: RunCommand) => new URLSearchParams(runPath(value).split('?')[1]);

describe('runPath', () => {
  it('fills in the form when it can show the command exactly', () => {
    const params = paramsOf(
      command({ batch: '10%', args: ['web', 'db'], kwargs: { saltenv: 'dev', pillar: { a: [1] } } })
    );
    expect(params.get('cli')).toBeNull();
    expect(params.get('batch')).toBe('10%');
    expect(params.get('args')).toBe('web,db');
    expect(params.get('kwargs')).toBe('saltenv=dev');
    expect(JSON.parse(params.get('pillar') ?? '')).toEqual({ a: [1] });
  });

  it.each([
    ['a comma in an argument', { args: ['echo a, b'] }],
    ['a typed argument', { args: [5] }],
    ['a typed keyword argument', { kwargs: { queue: true } }],
    ['a test that is off', { kwargs: { test: false } }],
    ['a function that ignores test', { fun: 'cmd.run', kwargs: { test: true } }],
    ['a list', { kwargs: { pkgs: ['vim', 'git'] } }],
  ])('uses the command line for %s', (_name, change) => {
    const original = command(change);
    const line = paramsOf(original).get('cli');
    expect(line).not.toBeNull();
    expect(parseCommandLine(line ?? '')).toEqual(original);
  });
});

describe('the test box', () => {
  const shown = (search: string) => {
    window.history.replaceState({}, '', search);
    return readForm().test;
  };

  it('is on for new commands and links', () => {
    expect(shown('/run')).toBe(true);
    expect(shown('/run?tgt=web1&fun=state.apply')).toBe(true);
  });

  it('shows how a past command ran', () => {
    expect(shown(runPath(command({})))).toBe(false);
    const tested = runPath(command({ kwargs: { test: true } }));
    expect(shown(tested)).toBe(true);
    expect(tested).not.toContain('cli=');
  });

  it('is only for functions that honor it', () => {
    const can = (client: RunCommand['client'], fun: string) => supportsTest({ client, fun });
    expect(can('local', 'state.apply')).toBe(true);
    expect(can('runner', 'state.orch')).toBe(true);
    expect(can('ssh', 'state.sls')).toBe(true);
    expect(can('local', 'cmd.run')).toBe(false);
    expect(can('local', 'state.low')).toBe(false);
    expect(can('local', 'state.template')).toBe(false);
    expect(can('ssh', 'state.high')).toBe(false);
    expect(can('wheel', 'state.apply')).toBe(false);
  });
});

describe('defaults', () => {
  const defaults = { target: 'os:Debian', target_type: 'grain', timeout: 30 };
  const read = (search: string) => {
    window.history.replaceState({}, '', `/run${search}`);
    const { tgt, tgtType, timeout, fun } = readForm(defaults);
    return { tgt, tgtType, timeout, fun };
  };

  it('fill in a new command', () => {
    expect(read('')).toEqual({ tgt: 'os:Debian', tgtType: 'grain', timeout: '30', fun: '' });
  });

  it('leave the target of a link alone', () => {
    expect(read('?tgt=web1')).toEqual({ tgt: 'web1', tgtType: 'glob', timeout: '30', fun: '' });
  });

  it('don’t change saved and past jobs', () => {
    expect(read('?tgt=web1&fun=test.ping')).toMatchObject({ tgtType: 'glob', timeout: '' });
    expect(read('?fun=test.ping')).toMatchObject({ tgt: '', tgtType: 'glob', timeout: '' });
  });
});

describe('a long target', () => {
  const long = Array.from({ length: 400 }, (_, index) => `minion${index}.example.org`).join(',');
  const open = (search: string) => window.history.replaceState(null, '', `/run${search}`);

  afterEach(() => {
    sessionStorage.clear();
    open('');
  });

  it('stays out of the address, but survives a reload', () => {
    open(`?${new URLSearchParams({ tgt: long, tgt_type: 'list', fun: 'test.ping' }).toString()}`);
    writeForm(readForm());
    expect(window.location.search.length).toBeLessThan(100);
    expect(readForm()).toMatchObject({ tgt: long, tgtType: 'list', fun: 'test.ping' });
    expect(isTargetLost()).toBe(false);
  });

  it('is never replaced by another target if the tab doesn’t know it', () => {
    open('?tgt_ref=x-1&tgt_type=list');
    expect(readForm({ target: '*', target_type: 'glob', timeout: 5 }).tgt).toBe('');
    expect(isTargetLost()).toBe(true);
  });

  it('leaves short targets in the address', () => {
    open('?tgt=web1&tgt_ref=x-1');
    writeForm({ ...readForm(), tgt: 'web2' });
    expect(window.location.search).toBe('?tgt=web2');
  });
});
