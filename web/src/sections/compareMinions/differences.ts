import { isDict } from 'src/utils/saltOutput.ts';

import { resultOf, type StateEntry } from '../conformityDetails/states.ts';

export interface Difference {
  /** The path of the value, such as "os_family" or "ip_interfaces:eth0". */
  path: string;
  /** Undefined where the minion doesn't have the value. */
  left?: string;
  right?: string;
  same: boolean;
  /** Set if both have the same items besides the shown ones, or in another order. */
  note?: string;
}

const isScalar = (value: unknown) => value === null || typeof value !== 'object';

const show = (value: unknown): string => {
  if (typeof value === 'string') return value === '' ? '""' : value;
  if (Array.isArray(value) && value.length > 0 && value.every(isScalar)) {
    return value.map(show).join(', ');
  }
  return JSON.stringify(value) ?? '';
};

/** Lists by their path all values that aren't dictionaries or lists of them. */
function flatten(value: unknown, path = '', found = new Map<string, unknown>()) {
  const entries = isDict(value)
    ? Object.entries(value)
    : Array.isArray(value) && !value.every(isScalar)
      ? value.map((item, index): [string, unknown] => [String(index), item])
      : [];
  if (entries.length === 0) found.set(path, value);
  entries.forEach(([key, item]) => flatten(item, path ? `${path}:${key}` : key, found));
  return found;
}

/** Leaves out what two lists share, so that one more package doesn't hide among hundreds. */
function compareLists(path: string, left: unknown[], right: unknown[]): Difference {
  const [inLeft, inRight] = [new Set(left), new Set(right)];
  const onlyLeft = left.filter((item) => !inRight.has(item));
  const onlyRight = right.filter((item) => !inLeft.has(item));
  if (onlyLeft.length === 0 && onlyRight.length === 0) {
    return { path, left: show(left), right: show(right), same: false, note: 'Another order' };
  }
  const shared = new Set(left.filter((item) => inRight.has(item))).size;
  return {
    path,
    left: onlyLeft.length > 0 ? show(onlyLeft) : undefined,
    right: onlyRight.length > 0 ? show(onlyRight) : undefined,
    same: false,
    note: shared > 0 ? `${shared} more in both` : undefined,
  };
}

/** Compares grains or pillar value by value, in the order of their paths. */
export function compareData(left: unknown, right: unknown): Difference[] {
  const [a, b] = [flatten(left), flatten(right)];
  // An empty dictionary has no path of its own.
  a.delete('');
  b.delete('');
  return [...new Set([...a.keys(), ...b.keys()])].sort().map((path) => {
    const [one, other] = [a.get(path), b.get(path)];
    const same = a.has(path) && b.has(path) && JSON.stringify(one) === JSON.stringify(other);
    if (!same && Array.isArray(one) && Array.isArray(other)) return compareLists(path, one, other);
    return {
      path,
      left: a.has(path) ? show(one) : undefined,
      right: b.has(path) ? show(other) : undefined,
      same,
    };
  });
}

const readable = (key: string) => {
  const [module, id, name, fun] = key.split('_|-');
  if (!fun) return key;
  return name === id ? `${module}.${fun}: ${id}` : `${module}.${fun}: ${id} (${name})`;
};

/** Compares which states two highstates ran and how those went. */
export function compareStates(left: StateEntry[], right: StateEntry[]): Difference[] {
  const labels = (states: StateEntry[]) =>
    new Map(states.map(({ key, state }) => [key, resultOf(state).label]));
  const [a, b] = [labels(left), labels(right)];
  return [...new Set([...a.keys(), ...b.keys()])].map((key) => ({
    path: readable(key),
    left: a.get(key),
    right: b.get(key),
    same: a.get(key) === b.get(key),
  }));
}

/** Grains that differ between any two machines, so that their differences say little. */
const ALWAYS_DIFFERENT = new Set([
  'id',
  'host',
  'hostname',
  'localhost',
  'nodename',
  'fqdn',
  'fqdns',
  'fqdn_ip4',
  'fqdn_ip6',
  'ipv4',
  'ipv6',
  'ip_interfaces',
  'ip4_interfaces',
  'ip6_interfaces',
  'hwaddr_interfaces',
  'machine_id',
  'serialnumber',
  'server_id',
  'uuid',
  'pid',
]);

export const isAlwaysDifferent = ({ path }: Difference) =>
  ALWAYS_DIFFERENT.has(path.split(':', 1)[0]);
