import { it, expect, describe } from 'vitest';

import {
  newStep,
  connected,
  savedAfter,
  addedAfter,
  type StepDraft,
  changedCondition,
} from './steps.ts';

const chain = (count: number): StepDraft[] =>
  Array.from({ length: count }, (_, key) => ({ ...newStep(key), job_id: key + 1 }));

const order = (drafts: StepDraft[]) => drafts.map(({ key }) => key);
const saved = (drafts: StepDraft[]) => drafts.map((step, index) => savedAfter(step, index, drafts));

describe('editing the graph of a rollout', () => {
  it('connects a step to a later one', () => {
    const next = connected(chain(3), 0, 2, 'failure') as StepDraft[];
    expect(saved(next)).toEqual([
      null,
      null,
      [
        { step: 1, when: 'success' },
        { step: 0, when: 'failure' },
      ],
    ]);
  });

  it('moves a step after the one it now waits for', () => {
    // 0 → 1, and 2 starts with the rollout. Let 1 wait for 2 as well.
    const drafts = chain(3).map((step) => (step.key === 2 ? { ...step, after: [] } : step));
    const next = connected(drafts, 2, 1, 'always') as StepDraft[];
    expect(order(next)).toEqual([0, 2, 1]);
    expect(saved(next)).toEqual([
      null,
      [],
      [
        { step: 0, when: 'success' },
        { step: 1, when: 'always' },
      ],
    ]);
  });

  it('refuses circles and doubles', () => {
    expect(connected(chain(3), 2, 0, 'success')).toMatch(/circle/);
    expect(connected(chain(3), 0, 1, 'failure')).toMatch(/already waits/);
    expect(connected(chain(3), 1, 1, 'failure')).toMatch(/itself/);
  });

  it('adds, changes and removes conditions', () => {
    const added = addedAfter(chain(2), 0, 'failure', 7);
    expect(saved(added)[2]).toEqual([{ step: 0, when: 'failure' }]);
    const changed = changedCondition(added, 0, 1, 'always');
    expect(saved(changed)[1]).toEqual([{ step: 0, when: 'always' }]);
    expect(saved(changedCondition(added, 0, 1, null))[1]).toEqual([]);
  });
});
