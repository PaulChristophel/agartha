import { it, expect, describe } from 'vitest';

import { runPath } from './form.ts';
import { parseCommandLine } from './cli.ts';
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
