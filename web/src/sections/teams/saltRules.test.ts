import { it, expect } from 'vitest';

import { readRules, commonName } from './saltRules.ts';

it('reads the rules of external_auth', () => {
  expect(
    readRules([
      'test.ping',
      { 'web*': ['state.*', { 'cmd.run': { args: ['uptime'] } }] },
      '@runner',
      { '@wheel': 'key.list_all' },
      { a: ['x'], b: ['y'] },
      'grains.*',
    ])
  ).toEqual([
    { target: 'All minions', functions: ['test.ping', 'grains.*'] },
    { target: 'web*', functions: ['state.*', '{"cmd.run":{"args":["uptime"]}}'] },
    { target: '@runner', functions: ['everything'] },
    { target: '@wheel', functions: ['key.list_all'] },
  ]);
  expect(readRules(null)).toEqual([]);
});

it('combines what is the same', () => {
  expect(
    readRules([
      'test.ping',
      { '*': ['test.ping', 'state.*'] },
      { web1: ['.*'] },
      { web2: ['.*'] },
      { web1: ['.*'] },
      { db1: ['test.ping'] },
    ])
  ).toEqual([
    { target: 'All minions', functions: ['test.ping', 'state.*'] },
    { target: 'web1, web2', functions: ['.*'] },
    { target: 'db1', functions: ['test.ping'] },
  ]);
});

it('compares groups by their common names', () => {
  expect(commonName('CN=Web-Admins,OU=Groups,DC=example')).toBe('web-admins');
  expect(commonName(' Web-Admins ')).toBe('web-admins');
});
