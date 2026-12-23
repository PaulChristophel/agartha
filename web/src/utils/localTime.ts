/** Turns the local time from an input, or any other valid time, into UTC. */
export const toTime = (time?: string | null) => {
  const date = new Date(time ?? '');
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
};
