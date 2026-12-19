import { it, expect, describe } from 'vitest';

import { loadPillar } from './yaml.ts';

describe('loadPillar', () => {
  it('expands merge keys instead of keeping a literal << entry', () => {
    expect(loadPillar('base: &base {x: 1, y: 1}\nweb:\n  <<: *base\n  y: 2')).toEqual({
      base: { x: 1, y: 1 },
      web: { x: 1, y: 2 },
    });
  });

  it('serializes dates, sets and prefixed integers the way Salt already receives them', () => {
    const pillar = loadPillar('day: 2024-01-02\nroles: !!set {web, db}\nmask: 0b11\nmode: 0o755');
    expect(JSON.parse(JSON.stringify(pillar))).toEqual({
      day: '2024-01-02T00:00:00.000Z',
      roles: { web: null, db: null },
      mask: 3,
      mode: 493,
    });
  });

  it('returns null for a commented-out pillar', () => {
    expect(loadPillar('# role: web')).toBeNull();
  });

  it('returns undefined for a blank pillar so it is left out of the request', () => {
    expect(loadPillar(' \n')).toBeUndefined();
  });

  it('rejects invalid YAML and multiple documents', () => {
    expect(() => loadPillar('a: [1')).toThrow();
    expect(() => loadPillar('a: 1\n---\nb: 2')).toThrow();
  });
});
