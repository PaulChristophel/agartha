import type { Minion } from 'src/hooks/saltMinion/useMinionPaginated.ts';

import { toColonNotation, toJSONPathNotation } from 'src/utils/grainKeys.ts';

/** Reads a list from the address, where commas separate its items. */
export const parseList = (text: string) => text.split(',').filter(Boolean);

export const parseKeys = (text: string) => parseList(text).map((key) => toColonNotation(key));

/** Turns keys such as "system:os" into the paths that the API expects. */
export const toKeyParam = (keys: string[]) =>
  keys
    .map((key) => toJSONPathNotation(key))
    .filter(Boolean)
    .join(',');

/** Turns a filter such as "system:os:Debian::string::not" into what the API expects. */
const toFilterPath = (filter: string) => {
  const [pathAndValue, type, ...operator] = filter.split('::');
  const lastColon = pathAndValue.lastIndexOf(':');
  if (!type || lastColon === -1) return '';
  const path = toJSONPathNotation(pathAndValue.slice(0, lastColon));
  if (!path) return '';
  return [`${path}:${pathAndValue.slice(lastColon + 1)}`, type, ...operator].join('::');
};

export const toFilterParam = (filters: string[]) =>
  filters.map(toFilterPath).filter(Boolean).join(',');

const csvCell = (value: unknown) => {
  if (value === null || value === undefined) return '';
  const text = typeof value === 'object' ? JSON.stringify(value) : String(value);
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
};

/** Not every minion has every value, so the columns come from all rows. */
const keysOf = (rows: Minion[], field: 'grains' | 'pillar') => [
  ...new Set(rows.flatMap((row) => Object.keys(row[field] ?? {}))),
];

export function toCSV(rows: Minion[]): string {
  const grains = keysOf(rows, 'grains');
  const pillar = keysOf(rows, 'pillar');
  return [
    [
      'minion_id',
      'alter_time',
      ...grains.map((key) => `grains.${key}`),
      ...pillar.map((key) => `pillar.${key}`),
    ],
    ...rows.map((row) => [
      row.minion_id,
      row.alter_time,
      ...grains.map((key) => row.grains?.[key]),
      ...pillar.map((key) => row.pillar?.[key]),
    ]),
  ]
    .map((cells) => cells.map(csvCell).join(','))
    .join('\n');
}
