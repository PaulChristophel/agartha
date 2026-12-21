import { it, expect, describe } from 'vitest';

import {
  moved,
  newStep,
  savedSteps,
  draftSteps,
  limitValid,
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
        wait: 0,
        approval: false,
        time_limit: 60,
      },
      {
        job_id: 2,
        answers: {},
        tgt: 'web*',
        tgtType: 'glob',
        wait: 15,
        approval: false,
        time_limit: 60,
      },
    ]);
    expect(totalMinutes(steps)).toBe(135);
    expect(savedSteps(draftSteps(steps))).toEqual(steps);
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
