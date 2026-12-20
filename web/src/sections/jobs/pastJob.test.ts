import { it, expect, describe } from 'vitest';

import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import { pendingMinions, commandFromLoad, unsuccessfulMinions } from './pastJob.ts';

describe('commandFromLoad', () => {
  it('separates keyword arguments from positional ones', () => {
    expect(
      commandFromLoad({
        fun: 'state.apply',
        tgt: ['a', 'b'],
        tgt_type: 'list',
        arg: ['web', { __kwarg__: true, test: true }, { plain: 1 }],
      })
    ).toMatchObject({
      tgt: 'a,b',
      tgtType: 'list',
      args: ['web', { plain: 1 }],
      kwargs: { test: true },
    });
  });

  it.each([
    ['runners', { fun: 'runner.jobs.list_jobs', tgt: 'master', arg: [] }],
    ['missing targets', { fun: 'test.ping' }],
    ['unknown target types', { fun: 'test.ping', tgt: '*', tgt_type: 'other' }],
    ['other data', 'text'],
  ])('rejects %s', (_name, load) => {
    expect(commandFromLoad(load)).toBeNull();
  });
});

describe('unsuccessfulMinions', () => {
  it('lists minions that failed or never answered', () => {
    const job = {
      targets: ['a', 'b', 'c'],
      returns: [
        { id: 'a', success: true },
        { id: 'b', success: false },
      ],
    } as unknown as JobDetails;
    expect(unsuccessfulMinions(job)).toEqual(['b', 'c']);
  });
});

it('lists the targeted minions that have not answered', () => {
  const returns = [{ id: 'b', success: false }];
  const job = (targets: string[] | null) => ({ targets, returns }) as unknown as JobDetails;
  expect(pendingMinions(job(['a', 'b', 'c']))).toEqual(['a', 'c']);
  expect(pendingMinions(job(null))).toEqual([]);
});
