import { it, expect } from 'vitest';

import { findText, withoutUnchanged } from './outputTools.ts';
import { parseAnsi, formatMinion, formatNested } from './saltOutput.ts';

const plain = (output: string) =>
  parseAnsi(output)
    .map((segment) => segment.text)
    .join('');

const state = (id: string, run: number, more: object) => ({
  [`cmd_|-${id}_|-${id}_|-run`]: {
    __run_num__: run,
    result: true,
    comment: `${id}\n\ndone`,
    changes: {},
    ...more,
  },
});

it('leaves out states that changed nothing', () => {
  const output = formatMinion(
    'web1',
    {
      ...state('fine', 0, {}),
      ...state('broken', 1, { result: false }),
      ...state('also-fine', 2, {}),
      ...state('changed', 3, { changes: { pid: 5 } }),
      ...state('would-change', 4, { result: null }),
      ...state('warned', 5, { warnings: ['old'] }),
      ...state('last', 6, {}),
    },
    true
  );
  const shown = plain(withoutUnchanged(`${output}\n${output.replaceAll('web1', 'web2')}`));
  const ids = [...shown.matchAll(/ID: (\S+)/g)].map((match) => match[1]);
  const wanted = ['broken', 'changed', 'would-change', 'warned'];
  expect(ids).toEqual([...wanted, ...wanted]);
  expect(shown).toMatch(/^web1:\n-{10}\n/);
  expect(shown).toMatch(/\n\nSummary for web1\n[\s\S]*Total run time: .*\nweb2:\n/);
  expect(shown).toContain('Total states run:     7');
});

it('leaves other output as it is', () => {
  const output = formatNested({ web1: { a: ['b', { c: 'd' }] } });
  expect(withoutUnchanged(output)).toBe(output);
});

it('finds text in any case, also across colors', () => {
  const segments = [{ text: 'Web', color: 'red' }, { text: '1 and web1 a.b' }];
  const { segments: found, count } = findText(segments, 'WEB1');
  expect(count).toBe(2);
  expect(found).toEqual([
    { text: 'Web', color: 'red', match: 0 },
    { text: '1', color: undefined, match: 0 },
    { text: ' and ', color: undefined },
    { text: 'web1', color: undefined, match: 1 },
    { text: ' a.b', color: undefined },
  ]);
  expect(findText(segments, 'a.b').count).toBe(1);
  expect(findText(segments, 'axb').count).toBe(0);
  expect(findText(segments, '')).toEqual({ segments, count: 0 });
});
