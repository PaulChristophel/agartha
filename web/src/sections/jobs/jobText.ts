import type { JobSummary } from 'src/hooks/jid/useJidPaginated.ts';

/** Salt stores whatever a job was started with, so nothing about its values is certain. */
export const text = (value: unknown) =>
  value === null || value === undefined
    ? ''
    : typeof value === 'object'
      ? JSON.stringify(value)
      : String(value);

/** A command can run several functions at once. */
export const functions = (fun: unknown) =>
  Array.isArray(fun) ? fun.map(text).join(', ') : text(fun);

export const describeTarget = (load: JobSummary | null) => {
  if (!Array.isArray(load?.tgt)) return text(load?.tgt);
  const more = (load.tgt_count ?? load.tgt.length) - load.tgt.length;
  return `${load.tgt.map(text).join(', ')}${more > 0 ? ` and ${more} more` : ''}`;
};
