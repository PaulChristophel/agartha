import { resolveInventory } from 'src/hooks/inventories/useInventories.ts';

import { ask, command } from './salt.ts';

// The server writes playbooks there, under names with their ID and version (runs/playbook.go).
const FOLDER = '/var/cache/salt/agartha/playbooks';

/** Finds the stored playbook behind a path on a minion. */
export function playbookFromPath(path: unknown): { id: string; version: string } | null {
  const match =
    typeof path === 'string' && path.startsWith(`${FOLDER}/`)
      ? /^(\d+)-v(\d+)-[0-9a-f]{12}(?:\.yml$|\/)/.exec(path.slice(FOLDER.length + 1))
      : null;
  return match && { id: match[1], version: match[2] };
}

// How long to wait, in milliseconds, for minions that may be down. The others take a second or two.
const FIRST_ANSWER = 20_000;

/** Sorts the minions by whether they can run playbooks. */
export async function checkMinions(tgt: string, tgtType: string) {
  const target = await resolveInventory({ tgt, tgtType });
  const returned = await ask(
    command({ ...target, fun: 'sys.list_functions', args: ['ansible.playbooks'] }),
    FIRST_ANSWER
  );
  const able: string[] = [];
  const unable: string[] = [];
  const silent: string[] = [];
  Object.entries(returned).forEach(([minion, functions]) => {
    if (!Array.isArray(functions)) silent.push(minion);
    else if (functions.includes('ansible.playbooks')) able.push(minion);
    else unable.push(minion);
  });
  return { able: able.sort(), unable: unable.sort(), silent: silent.sort() };
}
