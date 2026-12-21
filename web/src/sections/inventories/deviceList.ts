import type { Device, DeviceList, DeviceGroup } from 'src/hooks/inventories/useInventories.ts';

import { isDict } from 'src/utils/ansi.ts';

/** What Ansible and the server accept as the name of a device or a group. */
export const NAME = /^\w[\w.-]*$/;

/** All groups that devices or other groups name, with those that have variables or children. */
export function groupsOf({ devices, groups = [] }: DeviceList): (DeviceGroup & { size: number })[] {
  const names = new Set([
    ...groups.flatMap(({ name, children = [] }) => [name, ...children]),
    ...devices.flatMap((device) => device.groups ?? []),
  ]);
  return [...names].sort().map((name) => ({
    ...groups.find((group) => group.name === name),
    name,
    size: devices.filter((device) => device.groups?.includes(name)).length,
  }));
}

/** Adds devices and groups to a list. Those with the same name are replaced, but keep their keys. */
export function merge(list: DeviceList, added: DeviceList): DeviceList {
  const replace = <T extends { name: string }>(old: T[], next: T[]) => [
    ...old.filter(({ name }) => !next.some((item) => item.name === name)),
    ...next,
  ];
  return {
    devices: replace(
      list.devices,
      added.devices.map((device) => {
        const known = list.devices.find(({ name }) => name === device.name);
        return known?.host_keys && sameAddress(known, device)
          ? { ...device, host_keys: known.host_keys }
          : device;
      })
    ),
    groups: replace(list.groups ?? [], added.groups ?? []),
    variables: { ...list.variables, ...added.variables },
  };
}

export const sameAddress = (a: Device, b: Device) =>
  (a.address || a.name) === (b.address || b.name) && (a.port || 0) === (b.port || 0);

/** How the keys that a device shows compare with those that are trusted. */
export type KeyState = 'none' | 'new' | 'trusted' | 'changed';

export function keyState(trusted: string[] = [], shown: string[] = []): KeyState {
  if (shown.length === 0) return 'none';
  if (trusted.length === 0) return 'new';
  return shown.some((key) => trusted.includes(key)) ? 'trusted' : 'changed';
}

export interface TestResult {
  /** The SSH keys that each device shows. */
  keys: Record<string, string[]>;
  /** Whether Ansible could run a command on each device, or why not. */
  logins: Record<string, { ok: boolean; message: string }>;
}

/** Reads what a connection test returned from its runner. */
export function readTest(returned: unknown): TestResult {
  if (!isDict(returned)) throw new Error(String(returned || 'The runner returned nothing.'));
  if (returned.retcode !== 0) {
    throw new Error(String(returned.stderr || 'The test failed on the runner.'));
  }
  const { keys, output } = JSON.parse(String(returned.stdout)) as {
    keys: Record<string, string[]>;
    output: string;
  };
  const logins: TestResult['logins'] = {};
  let parsed: unknown;
  try {
    parsed = JSON.parse(output);
  } catch {
    throw new Error(output || 'Ansible returned nothing.');
  }
  const plays = isDict(parsed) && Array.isArray(parsed.plays) ? parsed.plays : [];
  const hosts: unknown = plays[0]?.tasks?.[0]?.hosts;
  Object.entries(isDict(hosts) ? hosts : {}).forEach(([name, result]) => {
    if (!isDict(result)) return;
    const ok = !result.unreachable && !result.failed;
    logins[name] = { ok, message: ok ? '' : String(result.msg || result.stderr || 'It failed.') };
  });
  return { keys, logins };
}

/** The fingerprint of a public key, as ssh-keygen -l shows it. */
export async function fingerprint(key: string): Promise<string> {
  const [type, blob] = key.split(' ');
  const bytes = Uint8Array.from(atob(blob), (letter) => letter.charCodeAt(0));
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
  return `${type} SHA256:${btoa(String.fromCharCode(...hash)).replace(/=+$/, '')}`;
}
