import { it, expect, describe } from 'vitest';

import { functionLabel, splitFunctions } from './saltFunctions.ts';

describe('splitFunctions', () => {
  it.each([
    ['', []],
    ['test.ping', ['test.ping']],
    ['test.ping,state.*', ['test.ping', 'state.*']],
    ['{state.sls,cmd.run}', ['{state.sls,cmd.run}']],
    [
      'test.ping,{state.sls,cmd.run},grains.items',
      ['test.ping', '{state.sls,cmd.run}', 'grains.items'],
    ],
    ['{state.sls,cmd.run}*', ['{state.sls,cmd.run}*']],
    ['{state.sls,cmd.run', ['{state.sls', 'cmd.run']],
  ])('splits %j', (list, functions) => {
    expect(splitFunctions(list)).toEqual(functions);
  });
});

it('names every function of a command without the braces', () => {
  expect(functionLabel('{state.sls,cmd.run}')).toBe('state.sls, cmd.run');
  expect(functionLabel('test.ping')).toBe('test.ping');
});
