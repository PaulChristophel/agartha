/** The address of the page that compares two minions. The second one can be chosen there. */
export const comparePath = (left: string, right = '') =>
  `/compare-minions?${new URLSearchParams({ a: left, ...(right && { b: right }) })}`;
