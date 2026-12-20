import { it, expect, describe } from 'vitest';

import { newTiming, readTiming, writeTiming, describeTiming } from './timing.ts';

describe('timing', () => {
  it.each([
    ['5 * * * *', 'Every hour at minute 5'],
    ['30 3 * * *', 'Daily at 03:30'],
    ['0 22 * * 1,5', 'Monday, Friday at 22:00'],
    ['0 4 31 * *', 'Monthly on day 31 at 04:00'],
    ['*/5 8-17 * * 1-5', '*/5 8-17 * * 1-5'],
    ['0 4 1 6 *', '0 4 1 6 *'],
    ['0 4 1 * 1', '0 4 1 * 1'],
  ])('reads %s and writes it back', (cron, text) => {
    expect(describeTiming(cron, null, 'UTC')).toBe(text);
    expect(writeTiming(readTiming(cron, null, 'UTC'), 'UTC')).toEqual({
      cron,
      run_at: null,
      error: '',
    });
  });

  it('keeps a single time in the chosen time zone', () => {
    const time = '2026-07-01T01:30:00.000Z';
    const timing = readTiming('', time, 'Asia/Tokyo');
    expect(timing).toMatchObject({ repeat: 'once', once: '2026-07-01T10:30' });
    expect(writeTiming(timing, 'Asia/Tokyo').run_at).toBe(time);
  });

  it.each([
    { repeat: 'once', once: '' },
    { repeat: 'hourly', minute: 60 },
    { repeat: 'daily', time: '' },
    { repeat: 'weekly', weekdays: [] },
    { repeat: 'monthly', day: 0 },
    { repeat: 'cron', cron: '* * *' },
  ] as const)('explains what is missing in %o', (change) => {
    expect(
      writeTiming({ ...newTiming, ...change, weekdays: [...(change.weekdays ?? [1])] }, 'UTC').error
    ).not.toBe('');
  });
});
