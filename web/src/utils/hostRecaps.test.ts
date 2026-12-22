import { it, expect, describe } from 'vitest';

import { recapFailed, recapSummary } from './hostRecaps.ts';

const recap = (host: string, counts: Partial<Record<string, number>> = {}) => ({
  host,
  ok: 1,
  changed: 0,
  failures: 0,
  unreachable: 0,
  skipped: 0,
  rescued: 0,
  ignored: 0,
  ...counts,
});

describe('host recaps', () => {
  it('sums up hosts by their worst result', () => {
    const hosts = [
      recap('a'),
      recap('b', { changed: 2 }),
      recap('c', { changed: 1, failures: 1 }),
      recap('d', { unreachable: 1 }),
    ];
    expect(hosts.map(recapFailed)).toEqual([false, false, true, true]);
    expect(recapSummary(hosts)).toBe('4 hosts: 1 ok, 1 changed, 2 failed');
    expect(recapSummary([recap('a')])).toBe('1 host: 1 ok');
  });
});
