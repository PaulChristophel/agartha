import type { Condition, SmartFilter } from 'src/hooks/inventories/useInventories.ts';

export const emptyFilter = (): SmartFilter => ({
  sources: [],
  names: [],
  groups: [],
  variables: [],
  facts: [],
});

/** Drops parts that an older server or an import left null. */
export const withoutNulls = (filter: SmartFilter): Partial<SmartFilter> =>
  Object.fromEntries(Object.entries(filter).filter(([, value]) => value !== null));

/** Splits "pi-*, lobby-*" into its parts. */
export const splitList = (text: string) =>
  text
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);

/** Reads lines such as "site = lobby". Lines without "=" are mistakes. */
export function readConditions(text: string): { conditions: Condition[]; bad: string[] } {
  const conditions: Condition[] = [];
  const bad: string[] = [];
  text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .forEach((line) => {
      const at = line.indexOf('=');
      const key = line.slice(0, at).trim();
      if (at < 0 || !/^[A-Za-z_][\w.]*$/.test(key)) bad.push(line);
      else conditions.push({ key, value: line.slice(at + 1).trim() });
    });
  return { conditions, bad };
}

export const conditionsText = (conditions: Condition[]) =>
  conditions.map(({ key, value }) => `${key} = ${value}`).join('\n');
