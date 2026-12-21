import { it, expect, describe } from 'vitest';

import type { StepAfter } from 'src/hooks/savedJobs/useSavedJobs.ts';

import { layOut, branches, describeConditions } from './graph.ts';

const after = (...conditions: [number, StepAfter['when']][]) => ({
  after: conditions.map(([step, when]) => ({ step, when })),
});

describe('rollout graph', () => {
  it('describes conditions', () => {
    expect(describeConditions({}, 1)).toBe('after step 1 succeeds');
    expect(describeConditions({ after: [] }, 1)).toBe('with the rollout');
    expect(describeConditions({ ...after([0, 'failure'], [1, 'always']), any: true }, 2)).toBe(
      'after step 1 fails or step 2 ends'
    );
  });

  it('knows plain sequences', () => {
    expect(branches([{}, {}, after([1, 'success'])])).toBe(false);
    expect(branches([{}, { after: [] }])).toBe(true);
    expect(branches([{}, after([0, 'failure'])])).toBe(true);
  });

  it('keeps lines and steps apart', () => {
    const { cells, edges, columns, rows } = layOut([
      {},
      after([0, 'success']),
      after([1, 'success']),
      after([0, 'failure'], [2, 'success']),
    ]);
    expect([columns, rows]).toEqual([4, 2]);
    const long = edges.find(({ from, to }) => from === 0 && to === 3);
    expect(long?.path).toHaveLength(4);
    const places = [...cells, ...(long?.path.slice(1, -1) ?? [])].map((cell) =>
      JSON.stringify(cell)
    );
    expect(new Set(places).size).toBe(places.length);
    expect(layOut([]).rows).toBe(0);
  });
});
