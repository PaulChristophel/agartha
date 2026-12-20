import { it, expect, describe } from 'vitest';

import { parseCommandLine } from './cli.ts';
import { runPath, readForm } from './form.ts';
import type { RunCommand } from './command.ts';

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
    ['a typed keyword argument', { kwargs: { test: true } }],
    ['a list', { kwargs: { pkgs: ['vim', 'git'] } }],
  ])('uses the command line for %s', (_name, change) => {
    const original = command(change);
    const line = paramsOf(original).get('cli');
    expect(line).not.toBeNull();
    expect(parseCommandLine(line ?? '')).toEqual(original);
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
