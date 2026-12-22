import { it, expect, describe } from 'vitest';

import { highlights } from './facts.ts';

describe('facts', () => {
  it('picks the facts people look for first and leaves out missing ones', () => {
    expect(
      highlights({
        ansible_hostname: 'pi1',
        ansible_distribution: 'Debian',
        ansible_distribution_version: '13',
        ansible_architecture: 'armv7l',
        ansible_memtotal_mb: 925,
        ansible_default_ipv4: { address: '192.0.2.1' },
        ansible_uptime_seconds: 3 * 86_400 + 5,
      })
    ).toEqual([
      ['Host name', 'pi1'],
      ['System', 'Debian 13'],
      ['Architecture', 'armv7l'],
      ['Memory', '925 MB'],
      ['Address', '192.0.2.1'],
      ['Up for', '3 days'],
    ]);
    expect(highlights({})).toEqual([]);
  });
});
