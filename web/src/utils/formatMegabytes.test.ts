import { it, expect } from 'vitest';

import formatMegabytes from './formatMegabytes.ts';

it.each([
  [0, '0 MB'],
  [512, '512 MB'],
  [2048, '2 GB'],
  [15953, '15.6 GB'],
  [1572864, '1.5 TB'],
  [undefined, 'N/A'],
  ['', 'N/A'],
])('shows %s as %s', (megabytes, text) => {
  expect(formatMegabytes(megabytes)).toBe(text);
});
