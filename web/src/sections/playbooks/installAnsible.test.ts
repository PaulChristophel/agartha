import { it, vi, expect } from 'vitest';

import { installAnsible } from './installAnsible.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn(), start: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: { get: mocks.get } }));
vi.mock('./salt.ts', () => ({ start: mocks.start, command: (value: object) => value }));

it('installs Ansible from the package index in the settings, if there is one', async () => {
  mocks.start.mockResolvedValue({ jid: '2026' });
  const states = async (pip_index: string) => {
    mocks.get.mockResolvedValue({ data: { pip_index } });
    expect(await installAnsible(['web1'])).toBe('2026');
    return mocks.start.mock.lastCall?.[0].args[0] as string;
  };
  expect(await states('')).toContain('    - upgrade: True\n    - order: 1\n');
  expect(await states('https://mirror.example.com/simple')).toContain(
    '    - upgrade: True\n    - index_url: "https://mirror.example.com/simple"\n    - order: 1\n'
  );
});

it('installs nothing when the setting can’t be read', async () => {
  mocks.start.mockClear();
  mocks.get.mockRejectedValue(new Error('offline'));
  await expect(installAnsible(['web1'])).rejects.toThrow('offline');
  expect(mocks.start).not.toHaveBeenCalled();
});
