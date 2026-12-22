import { it, expect, describe } from 'vitest';

import { splitList, withoutNulls, readConditions, conditionsText } from './smart.ts';

describe('smart list filters', () => {
  it('reads patterns and conditions as typed', () => {
    expect(splitList(' pi-*, ,lobby-? ')).toEqual(['pi-*', 'lobby-?']);
    expect(
      readConditions('site = lobby\n\n default_ipv4.address=10.* \nno equals\n1bad = x')
    ).toEqual({
      conditions: [
        { key: 'site', value: 'lobby' },
        { key: 'default_ipv4.address', value: '10.*' },
      ],
      bad: ['no equals', '1bad = x'],
    });
    expect(conditionsText([{ key: 'site', value: 'lobby' }])).toBe('site = lobby');
  });

  it('drops parts that are null', () => {
    expect(
      withoutNulls({ sources: [1], names: null, groups: [], variables: null, facts: [] } as never)
    ).toEqual({ sources: [1], groups: [], facts: [] });
  });
});
