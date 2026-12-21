import { it, expect, describe } from 'vitest';

import {
  moved,
  newStep,
  canMoveUp,
  savedSteps,
  draftSteps,
  limitValid,
  withoutStep,
  totalMinutes,
  formatMinutes,
} from './steps.ts';

describe('rollout steps', () => {
  it('formats minutes', () => {
    expect([0, 5, 60, 90].map(formatMinutes)).toEqual(['0 min', '5 min', '1 h', '1 h 30 min']);
  });

  it('drops the wait of whichever step comes first', () => {
    const drafts = [
      { ...newStep(0), job_id: 1, wait: '30' },
      { ...newStep(1), job_id: 2, wait: '15', tgt: ' web* ' },
    ];
    const steps = savedSteps(drafts);
    expect(steps).toEqual([
      {
        job_id: 1,
        answers: {},
        tgt: '',
        tgtType: 'glob',
        after: null,
        any: false,
        wait: 0,
        approval: false,
        time_limit: 60,
      },
      {
        job_id: 2,
        answers: {},
        tgt: 'web*',
        tgtType: 'glob',
        after: null,
        any: false,
        wait: 15,
        approval: false,
        time_limit: 60,
      },
    ]);
    expect(totalMinutes(steps)).toBe(135);
    expect(savedSteps(draftSteps(steps))).toEqual(steps);
  });

  it('keeps conditions while steps move and go', () => {
    const steps = [
      newStep(0),
      { ...newStep(1), after: [], wait: '5', approval: true },
      {
        ...newStep(2),
        any: true,
        after: [
          { key: 0, when: 'failure' as const },
          { key: 1, when: 'always' as const },
        ],
      },
    ];
    const saved = savedSteps(steps);
    expect(saved[1]).toMatchObject({ after: [], wait: 0, approval: false });
    expect(saved[2]).toMatchObject({
      any: true,
      after: [
        { step: 0, when: 'failure' },
        { step: 1, when: 'always' },
      ],
    });
    expect(savedSteps(draftSteps(saved))).toEqual(saved);
    expect([0, 1, 2].map((index) => canMoveUp(steps, index))).toEqual([false, true, false]);
    expect(savedSteps(moved(steps, 0, 1))[2].after).toEqual([
      { step: 1, when: 'failure' },
      { step: 0, when: 'always' },
    ]);

    const fewer = withoutStep(steps, 0);
    expect(savedSteps(fewer)[1]).toMatchObject({
      any: false,
      after: [{ step: 0, when: 'always' }],
    });
    expect(withoutStep(fewer, 1)[0].after).toBeNull();
  });

  it('checks the time limit', () => {
    const valid = ['1', '10080', '0', '10081', '', '1.5'].filter((time_limit) =>
      limitValid({ ...newStep(0), time_limit })
    );
    expect(valid).toEqual(['1', '10080']);
  });

  it('moves steps', () => {
    expect(moved(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'c', 'b']);
  });
});
