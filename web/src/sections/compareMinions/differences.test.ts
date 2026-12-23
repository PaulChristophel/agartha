import { it, expect, describe } from 'vitest';

import { compareData, compareStates, isAlwaysDifferent } from './differences.ts';

const changed = (left: unknown, right: unknown) =>
  compareData(left, right).filter(({ same }) => !same);

describe('compareData', () => {
  it('finds values inside dictionaries', () => {
    expect(
      changed(
        { os: 'Debian', dns: { domain: 'a', search: ['x'] }, cpus: 2 },
        { cpus: 2, dns: { search: ['x'], domain: 'b' }, os: 'Debian' }
      )
    ).toEqual([{ path: 'dns:domain', left: 'a', right: 'b', same: false }]);
  });

  it('tells missing values from empty ones', () => {
    expect(changed({ a: null, b: '' }, { b: null })).toEqual([
      { path: 'a', left: 'null', right: undefined, same: false },
      { path: 'b', left: '""', right: 'null', same: false },
    ]);
    expect(changed({ a: 1 }, { a: '1' })).toHaveLength(1);
    expect(changed({}, {})).toEqual([]);
  });

  it('shows only the items of a list that one lacks', () => {
    expect(changed({ roles: ['web', 'db', 'log'] }, { roles: ['web', 'log', 'dns'] })).toEqual([
      { path: 'roles', left: 'db', right: 'dns', same: false, note: '2 more in both' },
    ]);
    expect(changed({ roles: ['web'] }, { roles: ['web', 'db'] })[0].left).toBeUndefined();
    expect(changed({ roles: ['a', 'b'] }, { roles: ['b', 'a'] })[0].note).toBe('Another order');
  });

  it('looks into lists of dictionaries', () => {
    expect(changed({ gpus: [{ vendor: 'a' }] }, { gpus: [{ vendor: 'b' }] })[0].path).toBe(
      'gpus:0:vendor'
    );
  });

  it('knows the grains that every machine has its own of', () => {
    const [address, os] = changed({ ip_interfaces: { eth0: ['1'] }, os: 'a' }, { os: 'b' });
    expect([isAlwaysDifferent(address), isAlwaysDifferent(os)]).toEqual([true, false]);
  });
});

it('compares the results of states', () => {
  const key = 'pkg_|-nginx_|-nginx_|-installed';
  const other = 'file_|-config_|-/etc/nginx.conf_|-managed';
  expect(
    compareStates(
      [
        { key, state: { result: true } },
        { key: other, state: { result: true } },
      ],
      [{ key, state: { result: false } }]
    )
  ).toEqual([
    { path: 'pkg.installed: nginx', left: 'Succeeded', right: 'Failed', same: false },
    {
      path: 'file.managed: config (/etc/nginx.conf)',
      left: 'Succeeded',
      right: undefined,
      same: false,
    },
  ]);
});
