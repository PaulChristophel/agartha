import { it, expect, describe } from 'vitest';

import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import { failedMinions, pendingMinions, commandFromLoad } from './pastJob.ts';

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

  it('keeps the arguments of each function that ran in one command', () => {
    const arg = [['gtad', { __kwarg__: true, test: true }], ['uptime']];
    expect(commandFromLoad({ fun: ['state.sls', 'cmd.run'], tgt: '*', arg })).toMatchObject({
      fun: 'state.sls,cmd.run',
      args: arg,
      kwargs: {},
    });
    expect(commandFromLoad({ fun: ['state.sls'], tgt: '*', arg: [arg[0]] })).toMatchObject({
      fun: 'state.sls',
      args: ['gtad'],
      kwargs: { test: true },
    });
    expect(commandFromLoad({ fun: ['state.sls', 'cmd.run'], tgt: '*', arg: ['gtad'] })).toBeNull();
  });

  it('uses salt-ssh again for its jobs', () => {
    const load = { fun: 'test.ping', tgt: 'pi*', tgt_type: 'glob', arg: [] };
    expect(commandFromLoad(load, true)).toMatchObject({ client: 'ssh', tgt: 'pi*' });
    expect(commandFromLoad(load)).toMatchObject({ client: 'local' });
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

describe('failedMinions', () => {
  it('lists minions that answered without success', () => {
    const job = {
      targets: ['a', 'b', 'c'],
      returns: [
        { id: 'a', success: true },
        { id: 'b', success: false },
      ],
    } as unknown as JobDetails;
    expect(failedMinions(job)).toEqual(['b']);
  });
});

it('lists the targeted minions that have not answered', () => {
  const returns = [{ id: 'b', success: false }];
  const job = (targets: string[] | null) => ({ targets, returns }) as unknown as JobDetails;
  expect(pendingMinions(job(['a', 'b', 'c']))).toEqual(['a', 'c']);
  expect(pendingMinions(job(null))).toEqual([]);
});
