import { it, expect } from 'vitest';

import { toCsv, plainText } from './csv.ts';

it('quotes what CSV needs quoted', () => {
  expect(
    toCsv([
      ['a', 1, null],
      ['x,"y"', undefined, { b: 2 }],
    ])
  ).toBe('a,1,\n"x,""y""",,"{""b"":2}"');
});

it('disarms formulas', () => {
  expect(plainText('=1+1')).toBe("'=1+1");
  expect(plainText('--test')).toBe("'--test");
  expect(plainText('gtad test=True')).toBe('gtad test=True');
  expect(plainText()).toBe('');
});
