import { it, vi, expect } from 'vitest';

import { VERSIONS, installScript, environmentValid, installEnvironment } from './environments.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn(), start: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: { get: mocks.get } }));
vi.mock('../playbooks/salt.ts', () => ({ start: mocks.start, command: (value: object) => value }));

it('accepts only names of folders', () => {
  for (const name of ['', '2.16', 'network_old-1']) expect(environmentValid(name)).toBe(true);
  for (const name of ['..', '../x', 'a b', "a'", '$x', '-x']) {
    expect(environmentValid(name)).toBe(false);
  }
  expect(VERSIONS.every(environmentValid)).toBe(true);
});

it('installs the package of the version', () => {
  expect(installScript('2.16', '')).toContain("'ansible==9.*'");
  expect(installScript('2.22', '')).toContain("'ansible==15.*'");
  expect(installScript('2.16', '')).not.toContain('--index-url');
});

it('installs on the runner from the package index in the settings', async () => {
  mocks.get.mockResolvedValue({ data: { pip_index: 'https://mirror.example.com/simple' } });
  mocks.start.mockResolvedValue({ jid: '2027' });
  expect(await installEnvironment('runner1', '2.16')).toBe('2027');
  const sent = mocks.start.mock.lastCall?.[0];
  expect(sent).toMatchObject({ tgt: 'runner1', tgtType: 'list', fun: 'cmd.run_all' });
  expect(sent.args[0]).toContain("--index-url 'https://mirror.example.com/simple'");
});
