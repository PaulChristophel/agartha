import { it, expect, describe } from 'vitest';

import {
  merge,
  groupsOf,
  keyFiles,
  keyState,
  readTest,
  fingerprint,
  withoutKeyFiles,
} from './deviceList.ts';

describe('deviceList', () => {
  it('keeps trusted keys only while the address stays the same', () => {
    const old = {
      devices: [
        { name: 'a', address: '192.0.2.1', host_keys: ['k1'] },
        { name: 'b', address: '192.0.2.2', host_keys: ['k2'] },
        { name: 'c' },
      ],
      variables: { x: 1, y: 1 },
    };
    const added = {
      devices: [
        { name: 'a', address: '192.0.2.1', user: 'pi' },
        { name: 'b', address: '192.0.2.9' },
      ],
      variables: { y: 2 },
    };
    expect(merge(old, added)).toEqual({
      devices: [
        { name: 'c' },
        { name: 'a', address: '192.0.2.1', user: 'pi', host_keys: ['k1'] },
        { name: 'b', address: '192.0.2.9' },
      ],
      groups: [],
      variables: { x: 1, y: 2 },
    });
  });

  it('lists groups that only devices name', () => {
    expect(
      groupsOf({
        devices: [{ name: 'a', groups: ['pis'] }],
        groups: [{ name: 'site', children: ['pis', 'tiny'] }],
      })
    ).toEqual([
      { name: 'pis', size: 1 },
      { name: 'site', children: ['pis', 'tiny'], size: 0 },
      { name: 'tiny', size: 0 },
    ]);
  });

  it('finds and removes the paths of key files', () => {
    const list = {
      devices: [
        { name: 'a', variables: { ansible_ssh_private_key_file: '~/.ssh/a', room: 'x' } },
        { name: 'b' },
      ],
      groups: [{ name: 'pis', variables: { ansible_private_key_file: '/keys/pi' } }],
      variables: { ansible_ssh_private_key_file: '~/.ssh/a' },
    };
    expect(keyFiles(list)).toEqual(['/keys/pi', '~/.ssh/a']);
    expect(withoutKeyFiles(list)).toEqual({
      devices: [{ name: 'a', variables: { room: 'x' } }, { name: 'b' }],
      groups: [{ name: 'pis', variables: {} }],
      variables: {},
    });
    expect(keyFiles({ devices: [{ name: 'b' }] })).toEqual([]);
  });

  it('compares keys', () => {
    expect(keyState(['a'], [])).toBe('none');
    expect(keyState([], ['a'])).toBe('new');
    expect(keyState(['a'], ['b', 'a'])).toBe('trusted');
    expect(keyState(['a'], ['b'])).toBe('changed');
  });

  it('reads the result of a test', () => {
    const hosts = { a: { stdout: 'agartha' }, b: { unreachable: true, msg: 'No route' } };
    const output = JSON.stringify({ plays: [{ tasks: [{ hosts }] }], stats: {} });
    const stdout = JSON.stringify({ keys: { a: ['k'] }, output });
    expect(readTest({ retcode: 0, stdout, stderr: '' })).toEqual({
      keys: { a: ['k'] },
      logins: { a: { ok: true, message: '' }, b: { ok: false, message: 'No route' } },
    });
    expect(() => readTest({ retcode: 1, stdout: '', stderr: 'No Ansible' })).toThrow('No Ansible');
  });

  it('shows fingerprints like ssh-keygen', async () => {
    expect(
      await fingerprint(
        'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPDcXVtKKXcmoM2Sg8zcHHVbFhfC0eNPFyx0HT0N0rLi'
      )
    ).toMatch(/^ssh-ed25519 SHA256:[\w+/]{43}$/);
  });
});
