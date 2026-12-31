import { it, expect } from 'vitest';

import { toCSV, toFilterParam } from './minionFilters.ts';

it('quotes CSV values and takes the columns from all minions', () => {
  const row = { id: '1', alter_time: 't' };
  expect(
    toCSV([
      { ...row, minion_id: 'a', grains: { os: 'say "hi", you' } },
      { ...row, minion_id: 'b', grains: { roles: ['x', 'y'], cpus: 0 }, pillar: null },
    ])
  ).toBe(
    [
      'minion_id,alter_time,grains.os,grains.roles,grains.cpus',
      'a,t,"say ""hi"", you",,',
      'b,t,,"[""x"",""y""]",0',
    ].join('\n')
  );
});

it('tells hidden pillar from missing pillar', () => {
  const row = { id: '1', alter_time: 't' };
  expect(
    toCSV([
      { ...row, minion_id: 'a', pillar: { role: null } },
      { ...row, minion_id: 'b', pillar: { role: null }, pillar_hidden: true },
    ])
  ).toBe(['minion_id,alter_time,pillar.role', 'a,t,', 'b,t,(hidden)'].join('\n'));
});

it('leaves out filters that are not complete', () => {
  expect(toFilterParam(['os', 'os:Debian', ':x::string'])).toBe('');
  expect(toFilterParam(['os:Debian::string::not'])).toMatch(/os.*:Debian::string::not$/);
});
