import { ESC, cyan, green } from './ansi.ts';
import type { AnsiSegment } from './saltOutput.ts';

const RULE = '----------';
const UNCHANGED = green(RULE);
const SUMMARY = cyan('Summary for ').replace(`${ESC}[0m`, '');
const anyRule = new RegExp(`^${ESC}\\[[0-9;]*m${RULE}${ESC}\\[0m$`);

/**
 * Takes the states that succeeded without changing anything out of the output of state runs. Salt
 * writes these in green. Those with warnings stay.
 */
export function withoutUnchanged(output: string): string {
  if (!output.includes(UNCHANGED)) return output;
  const kept: string[] = [];
  let block: string[] | null = null;
  const endBlock = () => {
    if (block?.some((line) => line.includes('Warnings: '))) kept.push(...block);
    block = null;
  };
  const lines = output.split('\n');
  lines.forEach((line, index) => {
    // States only start at the margin, unless they are part of the changes of an orchestration.
    if (anyRule.test(line) || (line === '' && lines[index + 1]?.startsWith(SUMMARY))) endBlock();
    if (line === UNCHANGED) block = [];
    (block ?? kept).push(line);
  });
  endBlock();
  return kept.join('\n');
}

export interface FoundSegment extends AnsiSegment {
  /** Which match the text belongs to. */
  match?: number;
}

/** More would make the page slow. */
export const MAX_MATCHES = 1000;

/** Splits the segments so that each match of a text has its own, regardless of case. */
export function findText(
  segments: AnsiSegment[],
  wanted: string
): { segments: FoundSegment[]; count: number } {
  if (!wanted) return { segments, count: 0 };
  const text = segments.map((segment) => segment.text).join('');
  // Unlike toLowerCase, this never changes the length of the text.
  const pattern = new RegExp(wanted.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi');
  const starts: number[] = [];
  for (const found of text.matchAll(pattern)) {
    starts.push(found.index);
    if (starts.length === MAX_MATCHES) break;
  }

  const result: FoundSegment[] = [];
  let position = 0;
  let next = 0;
  segments.forEach(({ text: part, color }) => {
    const end = position + part.length;
    let from = position;
    // A match can go on in the next segment.
    while (next < starts.length && starts[next] < end) {
      const start = Math.max(starts[next], from);
      const stop = Math.min(starts[next] + wanted.length, end);
      if (start > from) result.push({ text: text.slice(from, start), color });
      result.push({ text: text.slice(start, stop), color, match: next });
      from = stop;
      if (starts[next] + wanted.length > end) break;
      next += 1;
    }
    if (from < end) result.push({ text: text.slice(from, end), color });
    position = end;
  });
  return { segments: result, count: starts.length };
}
