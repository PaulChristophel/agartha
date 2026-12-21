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

const KEY_FILES = ['ansible_ssh_private_key_file', 'ansible_private_key_file'];

/** The paths of SSH keys that an inventory names, which are files on the computer that runs Ansible. */
export function keyFiles({ devices, groups = [], variables }: DeviceList): string[] {
  const all = [
    variables,
    ...devices.map((item) => item.variables),
    ...groups.map((item) => item.variables),
  ];
  const paths = all.flatMap((values) => KEY_FILES.map((name) => values?.[name]).filter(Boolean));
  return [...new Set(paths.map(String))].sort();
}

/** Takes these paths out. */
export function withoutKeyFiles(list: DeviceList): DeviceList {
  const strip = <T extends { variables?: Record<string, unknown> }>(item: T): T =>
    item.variables
      ? {
          ...item,
          variables: Object.fromEntries(
            Object.entries(item.variables).filter(([name]) => !KEY_FILES.includes(name))
          ),
        }
      : item;
  return { ...strip(list), devices: list.devices.map(strip), groups: list.groups?.map(strip) };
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
