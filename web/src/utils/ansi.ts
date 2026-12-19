/** Text with ANSI colors, for output that looks like a console. */

export type Dict = Record<string, unknown>;

export const ESC = '\x1b';
const color = (code: string) => (text: string) => `${ESC}[${code}m${text}${ESC}[0m`;
export const red = color('0;31');
export const green = color('0;32');
export const cyan = color('0;36');
export const lightRed = color('0;1;31');
export const lightYellow = color('0;1;33');

export const isDict = (value: unknown): value is Dict =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

// Returned text may hold terminal control sequences, which must not reach the console.
const ESCAPE_SEQUENCE = new RegExp(
  `${ESC}(?:\\[[0-?]*[ -/]*[@-~]|\\][^\\x07${ESC}]*\\x07?|.)?`,
  'g'
);
export const clean = (text: string) =>
  text
    .replace(ESCAPE_SEQUENCE, '')
    .replace(/\r\n?/g, '\n')
    .replace(/(?![\n\t])\p{Cc}/gu, '');

/** Writes a scalar as Python does. */
export function scalar(value: unknown): string {
  if (value === null || value === undefined) return 'None';
  if (value === true) return 'True';
  if (value === false) return 'False';
  return clean(typeof value === 'string' ? value : (JSON.stringify(value) ?? String(value)));
}
