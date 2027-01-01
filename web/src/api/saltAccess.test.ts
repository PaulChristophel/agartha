import { it, expect } from 'vitest';

import { isFullAccess, eventsRefusal } from './saltAccess.ts';

const all = {
  all_minions: true,
  all_jobs: true,
  all_pillar: true,
  targets: [],
  pillar_targets: [],
  master_commands: false,
  cache_flush: true,
};

it('keeps events for users who can read all minions, jobs and pillar', () => {
  expect(isFullAccess(all)).toBe(true);
  expect(eventsRefusal(all)).toBeUndefined();
  expect(eventsRefusal(undefined)).toBeUndefined();
  expect(isFullAccess({ ...all, all_pillar: false })).toBe(false);
  expect(eventsRefusal({ ...all, all_pillar: false })).toMatch(/pillar of all minions/);
  expect(eventsRefusal({ ...all, all_minions: false, all_pillar: false })).toMatch(/manage all/);
});
