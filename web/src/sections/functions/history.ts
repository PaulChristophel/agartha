import type { FunctionDay, FunctionCount } from 'src/hooks/saltReturn/useFunctionHistory.ts';

/** Stands for all functions of runners on the Salt master. */
export const ALL_RUNNERS = 'runner.*';

export const chooses = (chosen: string[], fun: string) =>
  chosen.length === 0 ||
  chosen.some((name) => (name.endsWith('*') ? fun.startsWith(name.slice(0, -1)) : fun === name));

const dayText = (date: Date) =>
  [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-');

/** The first of so many days, today included. */
export const firstDay = (days: number, today = new Date()) =>
  dayText(new Date(today.getFullYear(), today.getMonth(), today.getDate() - days + 1));

/** Adds the days without returns. Those before the counts began stay out, since nobody knows them. */
export function fillDays(
  counted: FunctionDay[],
  days: number,
  since: string,
  today = new Date()
): FunctionDay[] {
  const byDay = new Map(counted.map((day) => [day.day, day]));
  return Array.from({ length: days }, (_, index) => firstDay(days - index, today))
    .filter((day) => day >= since)
    .map((day) => byDay.get(day) ?? { day, succeeded: 0, failed: 0 });
}

/** The functions with the most failures first, then those that ran most. */
export const byFailures = (a: FunctionCount, b: FunctionCount) =>
  b.failed - a.failed || b.succeeded - a.succeeded || a.fun.localeCompare(b.fun);

export const failedShare = (succeeded: number, failed: number) => {
  const runs = succeeded + failed;
  if (runs === 0) return '–';
  const share = (failed / runs) * 100;
  return share > 0 && share < 0.1 ? '<0.1%' : `${Math.round(share * 10) / 10}%`;
};

const nextDay = (day: string) => {
  const date = new Date(`${day}T00:00:00`);
  return dayText(new Date(date.getFullYear(), date.getMonth(), date.getDate() + 1));
};

/** Links to the returns behind a number, of all functions if none are given. */
export function returnsPath(functions: string[], since: string, until = '', onlyFailed = false) {
  const params = new URLSearchParams({ since: `${since}T00:00` });
  if (until) params.set('until', `${nextDay(until)}T00:00`);
  if (functions.length > 0) params.set('fun', functions.join(','));
  if (onlyFailed) params.set('success', 'false');
  return `/returns?${params.toString()}`;
}
